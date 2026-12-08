package httpapi

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

func metadataSettingsOut(s metadata.Settings) wire.MetadataSettings {
	out := wire.MetadataSettings{ProviderOrder: s.ProviderOrder, AutoFillTitleMatch: s.TitleMatch, FieldRules: []wire.MetadataFieldRule{}}
	for _, r := range s.Rules {
		out.FieldRules = append(out.FieldRules, wire.MetadataFieldRule{Field: r.Field, Mode: r.Mode, Providers: r.Providers, RecommendedProviders: metadata.RecommendedProviders[r.Field]})
	}
	return out
}

// managedBookLibraries lists the book libraries the administrator holds a grant on; onlineOnly keeps those allowed
// online lookup.
func (a *API) managedBookLibraries(ctx context.Context, onlineOnly bool) ([]uuid.UUID, error) {
	rows, err := a.Pool.Query(ctx, `SELECT g.library_id FROM user_library_grants g JOIN library_config c ON c.library_id = g.library_id
		JOIN libraries l ON l.id = g.library_id
		WHERE g.user_id = $1 AND l.content = 'books' AND (c.online_lookup OR NOT $2) ORDER BY 1`, principal(ctx).UserID, onlineOnly)
	if err != nil {
		return nil, a.fail(ctx, apperr.ErrUnavailable)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, a.fail(ctx, apperr.ErrUnavailable)
	}
	return ids, nil
}

// registerMetadataSettings mounts the server's online metadata settings and the full metadata scan (ADR-0133).
func (a *API) registerMetadataSettings(api huma.API) {
	const tag = "metadata"
	ready := func(ctx context.Context) error {
		if a.Enricher == nil || a.MetaScan == nil {
			return a.fail(ctx, apperr.ErrUnavailable)
		}
		return nil
	}

	get := adminOp(readOp(op("getMetadataSettings", http.MethodGet, "/admin/metadata/settings", "Online sources and the field rules of a full scan", tag)))
	get.Security = secured
	huma.Register(api, get, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.MetadataSettings], error) {
		if err := ready(ctx); err != nil {
			return nil, err
		}
		s, err := a.Enricher.GetSettings(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.MetadataSettings]{Body: metadataSettingsOut(s)}, nil
	})

	put := adminOp(writeOp(op("putMetadataSettings", http.MethodPut, "/admin/metadata/settings", "Replace the online sources and field rules", tag)))
	put.Security = secured
	huma.Register(api, put, func(ctx context.Context, in *struct{ Body wire.MetadataSettings }) (*bodyOut[wire.MetadataSettings], error) {
		if err := ready(ctx); err != nil {
			return nil, err
		}
		next := metadata.Settings{ProviderOrder: in.Body.ProviderOrder, TitleMatch: in.Body.AutoFillTitleMatch}
		for _, r := range in.Body.FieldRules {
			next.Rules = append(next.Rules, metadata.FieldRule{Field: r.Field, Mode: r.Mode, Providers: r.Providers})
		}
		s, err := a.Enricher.PutSettings(ctx, next)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.MetadataSettings]{Body: metadataSettingsOut(s)}, nil
	})

	type libraryPath struct {
		LibraryID string `path:"libraryId" format:"uuid"`
	}
	libraryRulesOut := func(lib uuid.UUID, rules []metadata.FieldRule) *bodyOut[wire.LibraryFieldRules] {
		out := wire.LibraryFieldRules{LibraryID: lib.String(), FieldRules: []wire.MetadataFieldRule{}}
		for _, r := range rules {
			out.FieldRules = append(out.FieldRules, wire.MetadataFieldRule{Field: r.Field, Mode: r.Mode, Providers: r.Providers, RecommendedProviders: metadata.RecommendedProviders[r.Field]})
		}
		return &bodyOut[wire.LibraryFieldRules]{Body: out}
	}

	getLib := adminOp(readOp(op("getLibraryFieldRules", http.MethodGet, "/admin/metadata/libraries/{libraryId}/field-rules", "A library's overrides of the field rules", tag)))
	getLib.Security = secured
	huma.Register(api, getLib, func(ctx context.Context, in *libraryPath) (*bodyOut[wire.LibraryFieldRules], error) {
		if err := ready(ctx); err != nil {
			return nil, err
		}
		lib := mustUUID(in.LibraryID)
		if err := a.manage(ctx, lib); err != nil {
			return nil, err
		}
		rules, err := a.Enricher.LibraryRules(ctx, lib)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return libraryRulesOut(lib, rules), nil
	})

	putLib := adminOp(writeOp(op("putLibraryFieldRules", http.MethodPut, "/admin/metadata/libraries/{libraryId}/field-rules", "Replace a library's overrides of the field rules", tag)))
	putLib.Security = secured
	huma.Register(api, putLib, func(ctx context.Context, in *struct {
		LibraryID string `path:"libraryId" format:"uuid"`
		Body      wire.PutLibraryFieldRules
	}) (*bodyOut[wire.LibraryFieldRules], error) {
		if err := ready(ctx); err != nil {
			return nil, err
		}
		lib := mustUUID(in.LibraryID)
		if err := a.manage(ctx, lib); err != nil {
			return nil, err
		}
		next := []metadata.FieldRule{}
		for _, r := range in.Body.FieldRules {
			next = append(next, metadata.FieldRule{Field: r.Field, Mode: r.Mode, Providers: r.Providers})
		}
		rules, err := a.Enricher.PutLibraryRules(ctx, lib, next)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return libraryRulesOut(lib, rules), nil
	})

	scans := func(ctx context.Context) (*bodyOut[wire.MetadataScanList], error) {
		libs, err := a.managedBookLibraries(ctx, false)
		if err != nil {
			return nil, err
		}
		rows, err := a.MetaScan.List(ctx, libs)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		out := wire.MetadataScanList{Items: []wire.MetadataScan{}}
		for _, r := range rows {
			s := wire.MetadataScan{ID: r.ID.String(), State: r.State, LibraryIDs: []string{}, CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
				Total: r.Total, Done: r.Done, Updated: r.Updated, NeedsReview: r.NeedsReview, NoMatch: r.NoMatch, Failed: r.Failed}
			for _, id := range r.LibraryIDs {
				if slices.Contains(libs, id) {
					s.LibraryIDs = append(s.LibraryIDs, id.String())
				}
			}
			if r.FinishedAt != nil {
				t := r.FinishedAt.UTC().Format(time.RFC3339)
				s.FinishedAt = &t
			}
			out.Items = append(out.Items, s)
		}
		return &bodyOut[wire.MetadataScanList]{Body: out}, nil
	}

	list := adminOp(readOp(op("listMetadataScans", http.MethodGet, "/admin/metadata/scans", "Recent full metadata scans", tag)))
	list.Security = secured
	huma.Register(api, list, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.MetadataScanList], error) {
		if err := ready(ctx); err != nil {
			return nil, err
		}
		return scans(ctx)
	})

	start := adminOp(writeOp(op("startMetadataScan", http.MethodPost, "/admin/metadata/scans", "Start a full metadata scan", tag)))
	start.Security, start.DefaultStatus = secured, http.StatusAccepted
	huma.Register(api, start, func(ctx context.Context, in *struct{ Body wire.StartMetadataScan }) (*bodyOut[wire.MetadataScanList], error) {
		if err := ready(ctx); err != nil {
			return nil, err
		}
		var one uuid.UUID
		if in.Body.LibraryID != "" {
			one = mustUUID(in.Body.LibraryID)
			if err := a.manage(ctx, one); err != nil {
				return nil, err
			}
		}
		libs, err := a.managedBookLibraries(ctx, true)
		if err != nil {
			return nil, err
		}
		if in.Body.LibraryID != "" {
			libs = slices.DeleteFunc(libs, func(id uuid.UUID) bool { return id != one })
		}
		if _, err := a.MetaScan.Start(ctx, principal(ctx).UserID, libs); err != nil {
			return nil, a.fail(ctx, err)
		}
		return scans(ctx)
	})

	type scanPath struct {
		ScanID string `path:"scanId" format:"uuid"`
	}
	items := adminOp(readOp(op("listMetadataScanItems", http.MethodGet, "/admin/metadata/scans/{scanId}/items", "Books a scan left for a person (at most 500)", tag)))
	items.Security = secured
	huma.Register(api, items, func(ctx context.Context, in *scanPath) (*bodyOut[wire.MetadataScanItemList], error) {
		if err := ready(ctx); err != nil {
			return nil, err
		}
		libs, err := a.managedBookLibraries(ctx, false)
		if err != nil {
			return nil, err
		}
		rows, err := a.MetaScan.Waiting(ctx, mustUUID(in.ScanID), libs)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		out := wire.MetadataScanItemList{Items: []wire.MetadataScanItem{}}
		for _, r := range rows {
			out.Items = append(out.Items, wire.MetadataScanItem{Kind: r.Kind, SubjectID: r.SubjectID.String(), TitleID: r.TitleID.String(), LibraryID: r.LibraryID.String(), Title: r.Title, Outcome: r.Outcome})
		}
		return &bodyOut[wire.MetadataScanItemList]{Body: out}, nil
	})

	cancel := adminOp(writeOp(op("cancelMetadataScan", http.MethodPost, "/admin/metadata/scans/{scanId}/cancel", "Stop a running metadata scan", tag)))
	cancel.Security, cancel.DefaultStatus = secured, http.StatusNoContent
	huma.Register(api, cancel, func(ctx context.Context, in *scanPath) (*noContent, error) {
		if err := ready(ctx); err != nil {
			return nil, err
		}
		libs, err := a.managedBookLibraries(ctx, false)
		if err != nil {
			return nil, err
		}
		return nil, a.fail2(ctx, a.MetaScan.Cancel(ctx, mustUUID(in.ScanID), libs))
	})
}
