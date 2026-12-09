package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// registerFollows mounts follows and the Coming soon page (ADR-0150 points 7 and 8). Each reader's follows are their
// own; the books listed come only from authors and series they can see.
func (a *API) registerFollows(api huma.API) {
	huma.Register(api, readOp(op("listFollows", http.MethodGet, "/follows", "The authors and series the caller follows, and started ones they unfollowed", "catalog")),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.FollowList], error) {
			out, err := a.Reading.Follows(ctx, principal(ctx).UserID)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.FollowList]{Body: out}, nil
		})

	huma.Register(api, writeOp(op("setFollow", http.MethodPost, "/follows", "Follow or unfollow an author or series the caller can see", "catalog")),
		func(ctx context.Context, in *struct{ Body wire.FollowChange }) (*bodyOut[wire.FollowList], error) {
			out, err := a.Reading.SetFollow(ctx, principal(ctx).UserID, in.Body)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.FollowList]{Body: out}, nil
		})

	huma.Register(api, readOp(op("listComingSoon", http.MethodGet, "/releases", "Books out within 60 days or announced that the caller's libraries lack", "catalog")),
		func(ctx context.Context, in *struct {
			Scope string `query:"scope" enum:"followed,all" default:"followed" doc:"followed: of followed authors and series; all: of every author and series the caller can see."`
		}) (*bodyOut[wire.ComingSoon], error) {
			out, err := a.Reading.ComingSoon(ctx, principal(ctx).UserID, in.Scope)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.ComingSoon]{Body: out}, nil
		})

	cover := readOp(op("getReleaseCover", http.MethodGet, "/releases/cover", "The stored cover of an author's new or coming book", "catalog"))
	jpegResponses(&cover, "The cover, always a JPEG")
	huma.Register(api, cover, func(ctx context.Context, in *struct {
		Provider string `query:"provider" enum:"hardcover" required:"true"`
		ID       string `query:"id" pattern:"^[0-9]{1,12}$" required:"true"`
	}) (*huma.StreamResponse, error) {
		img, version, err := a.Reading.ReleaseCover(ctx, principal(ctx).UserID, in.Provider, in.ID)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return storedImage(img, version, "private, no-cache"), nil
	})
}
