package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/updates"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

func (a *API) serverVersion() wire.ServerVersion {
	v := "unknown"
	if a.Updates != nil && a.Updates.Current != "" {
		v = a.Updates.Current
	}
	return wire.ServerVersion{Version: v, Channel: updates.Channel(v)}
}

func stamp(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func (a *API) updateStatus(ctx context.Context) (wire.UpdateStatus, error) {
	if a.Updates == nil {
		return wire.UpdateStatus{ServerVersion: a.serverVersion()}, nil
	}
	st, err := a.Updates.Status(ctx)
	if err != nil {
		return wire.UpdateStatus{}, err
	}
	out := wire.UpdateStatus{ServerVersion: a.serverVersion(), CheckEnabled: st.Enabled, CheckedAt: stamp(st.CheckedAt),
		UpdateAvailable: st.Available, Error: st.Error}
	if st.Latest != nil {
		out.Latest = &wire.UpdateRelease{Version: st.Latest.Version, Name: st.Latest.Name, URL: st.Latest.URL, PublishedAt: stamp(st.Latest.PublishedAt)}
	}
	return out, nil
}

// registerUpdates mounts the running version for everyone and the update check for administrators (ADR-0171).
func (a *API) registerUpdates(api huma.API) {
	huma.Register(api, readOp(op("getServerVersion", http.MethodGet, "/server-version", "The Litara version this server runs", "discovery")),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.ServerVersion], error) {
			return &bodyOut[wire.ServerVersion]{Body: a.serverVersion()}, nil
		})

	const tag = "admin"
	gs := adminOp(op("getUpdateStatus", http.MethodGet, "/admin/updates", "The running version and whether a newer Litara release is out", tag))
	gs.Security = secured
	huma.Register(api, gs, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.UpdateStatus], error) {
		st, err := a.updateStatus(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.UpdateStatus]{Body: st}, nil
	})

	ps := adminOp(writeOp(op("setUpdateCheck", http.MethodPut, "/admin/updates", "Turn the daily check for new Litara releases on or off", tag)))
	ps.Security = secured
	huma.Register(api, ps, func(ctx context.Context, in *struct{ Body wire.UpdateCheckChange }) (*bodyOut[wire.UpdateStatus], error) {
		if a.Updates == nil {
			return nil, a.fail(ctx, apperr.ErrNotFound)
		}
		if err := a.Updates.SetEnabled(ctx, in.Body.Enabled, principal(ctx).UserID); err != nil {
			return nil, a.fail(ctx, err)
		}
		if in.Body.Enabled {
			_ = a.Updates.Check(ctx) // turning it on checks at once; a failure is recorded in the status
		}
		st, err := a.updateStatus(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.UpdateStatus]{Body: st}, nil
	})

	cn := adminOp(writeOp(op("checkForUpdates", http.MethodPost, "/admin/updates/check", "Ask GitHub for new Litara releases now", tag)))
	cn.Security = secured
	huma.Register(api, cn, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.UpdateStatus], error) {
		if a.Updates == nil {
			return nil, a.fail(ctx, apperr.ErrNotFound)
		}
		_ = a.Updates.Check(ctx) // a failure is recorded and answered in error
		st, err := a.updateStatus(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.UpdateStatus]{Body: st}, nil
	})
}
