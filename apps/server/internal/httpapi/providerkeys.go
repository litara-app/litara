package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

type providerKeyPath struct {
	Provider string `path:"provider" enum:"hardcover,google_books,goodreads"`
}

func providerKeyOut(s metadata.KeyState) wire.ProviderKey {
	return wire.ProviderKey{Provider: s.Provider, State: s.State, Hint: s.Hint, UpdatedAt: s.UpdatedAt}
}

// registerProviderKeys mounts the administrator's online metadata keys (ADR-0132). Keys are write-only: responses
// carry only whether one is set and a masked hint.
func (a *API) registerProviderKeys(api huma.API) {
	const tag = "metadata"
	store := func() (*metadata.KeyStore, error) {
		if a.ProviderKeys == nil {
			return nil, apperr.New(http.StatusServiceUnavailable, "unavailable", "Provider keys are not available on this server.")
		}
		return a.ProviderKeys, nil
	}

	list := adminOp(readOp(op("listProviderKeys", http.MethodGet, "/admin/provider-keys", "Which online metadata sources have a key, masked", tag)))
	list.Security = secured
	huma.Register(api, list, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.ProviderKeyList], error) {
		s, err := store()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		states, err := s.List(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		out := wire.ProviderKeyList{Items: make([]wire.ProviderKey, 0, len(states))}
		for _, st := range states {
			out.Items = append(out.Items, providerKeyOut(st))
		}
		return &bodyOut[wire.ProviderKeyList]{Body: out}, nil
	})

	set := adminOp(writeOp(op("setProviderKey", http.MethodPut, "/admin/provider-keys/{provider}", "Store a source's key (write-only)", tag)))
	set.Security = secured
	huma.Register(api, set, func(ctx context.Context, in *struct {
		Provider string `path:"provider" enum:"hardcover,google_books,goodreads"`
		Body     wire.SetProviderKey
	}) (*bodyOut[wire.ProviderKey], error) {
		s, err := store()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		st, err := s.Set(ctx, in.Provider, in.Body.Key)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.ProviderKey]{Body: providerKeyOut(st)}, nil
	})

	clear := adminOp(writeOp(op("clearProviderKey", http.MethodDelete, "/admin/provider-keys/{provider}", "Remove a source's key", tag)))
	clear.Security = secured
	huma.Register(api, clear, func(ctx context.Context, in *providerKeyPath) (*bodyOut[wire.ProviderKey], error) {
		s, err := store()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		st, err := s.Clear(ctx, in.Provider)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.ProviderKey]{Body: providerKeyOut(st)}, nil
	})
}
