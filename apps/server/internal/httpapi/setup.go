package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// registerSetup mounts first-run setup (ADR-0119). Both routes work without signing in.
func (a *API) registerSetup(api huma.API) {
	huma.Register(api, publicOp(op("setupStatus", http.MethodGet, "/setup", "Whether the server still needs its first account", "setup")),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.SetupStatus], error) {
			needed, err := a.Accounts.SetupNeeded(ctx)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.SetupStatus]{Body: wire.SetupStatus{Needed: needed, Enabled: needed && a.Config.SetupPassword != ""}}, nil
		})

	sa := publicOp(op("setupAdmin", http.MethodPost, "/setup/admin", "Create the first administrator with the setup password", "setup"))
	sa.DefaultStatus = http.StatusCreated
	huma.Register(api, sa, func(ctx context.Context, in *struct{ Body wire.SetupAdmin }) (*bodyOut[wire.SetupResult], error) {
		u, err := a.Accounts.SetupAdmin(ctx, a.Config.SetupPassword, in.Body)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.SetupResult]{Body: wire.SetupResult{User: u, MediaRoots: append([]string{}, a.Config.MediaRoots()...)}}, nil
	})
}
