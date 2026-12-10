package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// registerSchedule mounts Upkeep > Schedule (ADR-0165): every job the server runs on its own, and Run now.
func (a *API) registerSchedule(api huma.API) {
	const tag = "admin"
	ls := adminOp(op("listScheduledJobs", http.MethodGet, "/admin/schedule",
		"Every job the server runs on its own: last run, last success, failures and next run", tag))
	ls.Security = secured
	huma.Register(api, ls, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.ScheduledJobList], error) {
		out := wire.ScheduledJobList{Items: []wire.ScheduledJob{}}
		if a.Schedule == nil {
			return &bodyOut[wire.ScheduledJobList]{Body: out}, nil
		}
		items, err := a.Schedule.List(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		out.Items = items
		return &bodyOut[wire.ScheduledJobList]{Body: out}, nil
	})

	rn := adminOp(op("runScheduledJob", http.MethodPost, "/admin/schedule/{key}/run", "Start a scheduled job now, out of turn", tag))
	rn.Security, rn.DefaultStatus = secured, http.StatusAccepted
	huma.Register(api, rn, func(ctx context.Context, in *struct {
		Key string `path:"key" maxLength:"64" pattern:"^[a-z0-9_]+$"`
	}) (*struct{}, error) {
		if a.Schedule == nil {
			return nil, a.fail(ctx, apperr.ErrNotFound)
		}
		if err := a.Schedule.Run(ctx, in.Key); err != nil {
			return nil, a.fail(ctx, err)
		}
		return nil, nil
	})
}
