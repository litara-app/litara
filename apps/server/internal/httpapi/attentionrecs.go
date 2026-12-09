package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Suggested fixes for Needs attention (ADR-0149 decision 8): an agent suggests, an administrator applies.

func (a *API) registerAttentionRecommendations(api huma.API) {
	type AttentionItemIn struct {
		ReviewID string `path:"reviewId" format:"uuid"`
	}
	// openItem finds an open item the caller manages.
	openItem := func(ctx context.Context, id uuid.UUID) error {
		item, err := sqlcgen.New(a.Pool).GetReviewItem(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return a.fail(ctx, apperr.ErrNotFound)
		}
		if err != nil {
			return a.fail(ctx, apperr.ErrUnavailable)
		}
		if err := a.manage(ctx, item.LibraryID); err != nil {
			return err
		}
		if item.State != "open" {
			return a.fail(ctx, apperr.New(http.StatusConflict, "review_closed", "This review item is already resolved."))
		}
		return nil
	}

	put := adminOp(op("recommendAttention", http.MethodPut, "/admin/attention/{reviewId}/recommendation",
		"Suggest an answer for a Needs attention item, for an administrator to apply (AI agents only)", "agents"))
	put.Security, put.DefaultStatus = secured, http.StatusNoContent
	huma.Register(api, put, func(ctx context.Context, in *struct {
		AttentionItemIn
		Body wire.AttentionRecommendationWrite
	}) (*noContent, error) {
		p := principal(ctx)
		if p.Kind != "agent" {
			return nil, a.fail(ctx, apperr.New(http.StatusForbidden, "agents_only", "Only an AI agent leaves suggestions; resolve the item instead."))
		}
		id := mustUUID(in.ReviewID)
		if err := openItem(ctx, id); err != nil {
			return nil, err
		}
		res, err := json.Marshal(in.Body.Resolution)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		grant := uuid.NullUUID{UUID: p.SessionID, Valid: p.SessionID != uuid.Nil}
		err = sqlcgen.New(a.Pool).UpsertAttentionRecommendation(ctx, sqlcgen.UpsertAttentionRecommendationParams{
			ReviewID: id, Resolution: res, Note: in.Body.Note, GrantID: grant, ClientName: p.DeviceName,
			UserID: uuid.NullUUID{UUID: p.UserID, Valid: true}})
		return nil, a.fail2(ctx, err)
	})

	del := adminOp(op("dismissAttentionRecommendation", http.MethodDelete, "/admin/attention/{reviewId}/recommendation",
		"Dismiss an agent's suggested answer; the item stays open", "agents"))
	del.Security, del.DefaultStatus = secured, http.StatusNoContent
	huma.Register(api, del, func(ctx context.Context, in *AttentionItemIn) (*noContent, error) {
		id := mustUUID(in.ReviewID)
		item, err := sqlcgen.New(a.Pool).GetReviewItem(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, a.fail(ctx, apperr.ErrNotFound)
		}
		if err != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		if err := a.manage(ctx, item.LibraryID); err != nil {
			return nil, err
		}
		_, err = sqlcgen.New(a.Pool).DeleteAttentionRecommendation(ctx, id)
		return nil, a.fail2(ctx, err)
	})
}

// attachRecommendations adds each item's suggested answer, if an agent left one.
func (a *API) attachRecommendations(ctx context.Context, items []wire.AttentionItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		if id, err := uuid.Parse(it.ID); err == nil {
			ids = append(ids, id)
		}
	}
	rows, err := sqlcgen.New(a.Pool).ListAttentionRecommendations(ctx, ids)
	if err != nil {
		return err
	}
	byID := map[string]*wire.AttentionRecommendation{}
	for _, r := range rows {
		rec := &wire.AttentionRecommendation{Note: r.Note, ClientName: r.ClientName, Username: r.Username, CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339)}
		if err := json.Unmarshal(r.Resolution, &rec.Resolution); err != nil {
			continue
		}
		byID[r.ReviewID.String()] = rec
	}
	for i := range items {
		items[i].Recommendation = byID[items[i].ID]
	}
	return nil
}
