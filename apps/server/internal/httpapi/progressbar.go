package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// progressBarSettings reads the server default and the caller's own choice (ADR-0176).
func (a *API) progressBarSettings(ctx context.Context) (wire.ProgressBarSettings, error) {
	q := sqlcgen.New(a.Pool)
	def, err := q.GetProgressBarDefault(ctx)
	if err != nil {
		return wire.ProgressBarSettings{}, err
	}
	mine, err := q.GetUserProgressBar(ctx, principal(ctx).UserID)
	if err != nil {
		return wire.ProgressBarSettings{}, err
	}
	out := wire.ProgressBarSettings{Default: def, Choice: "default", Effective: def}
	if mine != "" {
		out.Choice, out.Effective = mine, mine
	}
	return out, nil
}

// registerProgressBar mounts the cover progress settings (ADR-0176): each person sets their own choice for titles read
// and heard at once, an administrator sets the default.
func (a *API) registerProgressBar(api huma.API) {
	const tag = "reading"
	huma.Register(api, readOp(op("getProgressBar", http.MethodGet, "/progress-bar", "How covers show reading progress for a title read and heard at once", tag)),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.ProgressBarSettings], error) {
			out, err := a.progressBarSettings(ctx)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ProgressBarSettings]{Body: out}, nil
		})

	huma.Register(api, writeOp(op("setProgressBar", http.MethodPut, "/progress-bar", "Choose how your covers show progress for a title read and heard at once", tag)),
		func(ctx context.Context, in *struct{ Body wire.ProgressBarChoice }) (*bodyOut[wire.ProgressBarSettings], error) {
			q := sqlcgen.New(a.Pool)
			var err error
			if in.Body.Choice == "default" {
				err = q.ClearUserProgressBar(ctx, principal(ctx).UserID)
			} else {
				err = q.SetUserProgressBar(ctx, sqlcgen.SetUserProgressBarParams{UserID: principal(ctx).UserID, Combined: in.Body.Choice})
			}
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			out, err := a.progressBarSettings(ctx)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ProgressBarSettings]{Body: out}, nil
		})

	ps := adminOp(writeOp(op("setProgressBarDefault", http.MethodPut, "/admin/progress-bar", "Set how covers show progress for a title read and heard at once, for everyone who has not chosen", "admin")))
	ps.Security = secured
	huma.Register(api, ps, func(ctx context.Context, in *struct{ Body wire.ProgressBarDefault }) (*bodyOut[wire.ProgressBarSettings], error) {
		by := uuid.NullUUID{UUID: principal(ctx).UserID, Valid: true}
		if err := sqlcgen.New(a.Pool).SetProgressBarDefault(ctx, sqlcgen.SetProgressBarDefaultParams{Combined: in.Body.Default, UpdatedBy: by}); err != nil {
			return nil, a.fail(ctx, err)
		}
		out, err := a.progressBarSettings(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.ProgressBarSettings]{Body: out}, nil
	})
}
