package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// guideLinksOn reads the administrator's switch (ADR-0158). A database without the row reads as on, the default.
func (a *API) guideLinksOn(ctx context.Context) (bool, error) {
	st, err := sqlcgen.New(a.Pool).GetGuideLinkSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	return st.Enabled, err
}

// registerGuideLinks mounts the guide links switch (ADR-0158): any signed-in user reads it, an administrator sets it.
func (a *API) registerGuideLinks(api huma.API) {
	const tag = "admin"
	huma.Register(api, readOp(op("getGuideLinks", http.MethodGet, "/guide-links", "Whether page titles link to their guide in the documentation", tag)),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.GuideLinks], error) {
			on, err := a.guideLinksOn(ctx)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.GuideLinks]{Body: wire.GuideLinks{Enabled: on}}, nil
		})

	ps := adminOp(writeOp(op("setGuideLinks", http.MethodPut, "/admin/guide-links", "Show or hide the guide links beside page titles", tag)))
	ps.Security = secured
	huma.Register(api, ps, func(ctx context.Context, in *struct{ Body wire.GuideLinksChange }) (*bodyOut[wire.GuideLinks], error) {
		by := uuid.NullUUID{UUID: principal(ctx).UserID, Valid: true}
		if err := sqlcgen.New(a.Pool).SetGuideLinksEnabled(ctx, sqlcgen.SetGuideLinksEnabledParams{Enabled: in.Body.Enabled, UpdatedBy: by}); err != nil {
			return nil, a.fail(ctx, err)
		}
		on, err := a.guideLinksOn(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.GuideLinks]{Body: wire.GuideLinks{Enabled: on}}, nil
	})
}
