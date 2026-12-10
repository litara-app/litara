package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/hardcover"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

func hardcoverOut(a hardcover.Account) wire.HardcoverAccount {
	out := wire.HardcoverAccount{State: a.State, ConnectedAt: a.ConnectedAt, Sync: wire.HardcoverSync{
		Push: wire.HardcoverPush{Status: a.Sync.PushStatus, Progress: a.Sync.PushProgress, Dates: a.Sync.PushDates, Rating: a.Sync.PushRating, Review: a.Sync.PushReview, Owned: a.Sync.PushOwned},
		Pull: wire.HardcoverPull{Status: a.Sync.PullStatus, Dates: a.Sync.PullDates, Rating: a.Sync.PullRating, Review: a.Sync.PullReview},
	}}
	if a.Username != "" {
		out.Username = &a.Username
	}
	if a.LastError != "" {
		out.LastError = &a.LastError
	}
	if l := a.LastSync; l != nil {
		ls := &wire.HardcoverLastSync{At: l.At, Sent: int64(l.Sent), Failed: int64(l.Failed), Running: l.Running,
			Matched: int64(l.Matched), NotFound: int64(l.NotFound)}
		if l.Error != "" {
			e := l.Error
			ls.Error = &e
		}
		out.LastSync = ls
	}
	if s := a.SignIn; s != nil {
		si := &wire.HardcoverSignIn{UserCode: s.UserCode, VerificationURI: s.VerificationURI, ExpiresAt: s.ExpiresAt, Interval: int64(s.Interval)}
		if s.VerificationURIComplete != "" {
			v := s.VerificationURIComplete
			si.VerificationURIComplete = &v
		}
		out.SignIn = si
	}
	return out
}

// registerHardcover mounts each person's own Hardcover connection (ADR-0169). Every route acts on the caller only.
func (a *API) registerHardcover(api huma.API) {
	const tag = "hardcover"
	svc := func() (*hardcover.Service, error) {
		if a.Hardcover == nil {
			return nil, apperr.New(http.StatusServiceUnavailable, "unavailable", "Hardcover is not available on this server.")
		}
		return a.Hardcover, nil
	}
	reply := func(ctx context.Context, acct hardcover.Account, err error) (*bodyOut[wire.HardcoverAccount], error) {
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.HardcoverAccount]{Body: hardcoverOut(acct)}, nil
	}
	call := func(ctx context.Context, f func(*hardcover.Service) (hardcover.Account, error)) (*bodyOut[wire.HardcoverAccount], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		acct, err := f(s)
		return reply(ctx, acct, err)
	}

	huma.Register(api, readOp(op("getHardcoverAccount", http.MethodGet, "/hardcover", "The caller's Hardcover connection and sync choices", tag)),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.HardcoverAccount], error) {
			return call(ctx, func(s *hardcover.Service) (hardcover.Account, error) { return s.Get(ctx, principal(ctx).UserID) })
		})

	huma.Register(api, writeOp(op("startHardcoverSignIn", http.MethodPost, "/hardcover/sign-in", "Start signing in to Hardcover with a device code", tag)),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.HardcoverAccount], error) {
			return call(ctx, func(s *hardcover.Service) (hardcover.Account, error) {
				return s.StartSignIn(ctx, principal(ctx).UserID)
			})
		})

	huma.Register(api, writeOp(op("checkHardcoverSignIn", http.MethodPost, "/hardcover/sign-in/check", "Check whether the Hardcover sign-in was approved", tag)),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.HardcoverAccount], error) {
			return call(ctx, func(s *hardcover.Service) (hardcover.Account, error) { return s.Poll(ctx, principal(ctx).UserID) })
		})

	huma.Register(api, writeOp(op("disconnectHardcover", http.MethodDelete, "/hardcover", "Disconnect Hardcover and revoke Litara's sign-in", tag)),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.HardcoverAccount], error) {
			return call(ctx, func(s *hardcover.Service) (hardcover.Account, error) { return s.Disconnect(ctx, principal(ctx).UserID) })
		})

	huma.Register(api, writeOp(op("setHardcoverSync", http.MethodPut, "/hardcover/sync", "Choose what syncs with Hardcover in each direction", tag)),
		func(ctx context.Context, in *struct{ Body wire.HardcoverSync }) (*bodyOut[wire.HardcoverAccount], error) {
			b := in.Body
			c := hardcover.Sync{PushStatus: b.Push.Status, PushProgress: b.Push.Progress, PushDates: b.Push.Dates, PushRating: b.Push.Rating,
				PushReview: b.Push.Review, PushOwned: b.Push.Owned, PullStatus: b.Pull.Status, PullDates: b.Pull.Dates, PullRating: b.Pull.Rating, PullReview: b.Pull.Review}
			return call(ctx, func(s *hardcover.Service) (hardcover.Account, error) { return s.SetSync(ctx, principal(ctx).UserID, c) })
		})

	huma.Register(api, writeOp(op("pushToHardcover", http.MethodPost, "/hardcover/push", "Send the caller's changes to Hardcover now", tag)),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.HardcoverAccount], error) {
			return call(ctx, func(s *hardcover.Service) (hardcover.Account, error) {
				user := principal(ctx).UserID
				acct, err := s.Get(ctx, user)
				if err != nil {
					return acct, err
				}
				if acct.State != hardcover.StateConnected {
					return acct, apperr.New(http.StatusConflict, "hardcover_not_connected", "Connect Hardcover first.")
				}
				s.PushSoon(user)
				if acct.LastSync != nil {
					acct.LastSync.Running = true
				}
				return acct, nil
			})
		})

	huma.Register(api, readOp(op("listHardcoverUnmatched", http.MethodGet, "/hardcover/unmatched", "The caller's titles that Hardcover did not have", tag)),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.HardcoverUnmatchedList], error) {
			s, err := svc()
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			list, err := s.Unmatched(ctx, principal(ctx).UserID)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			out := wire.HardcoverUnmatchedList{Items: make([]wire.HardcoverUnmatched, 0, len(list))}
			for _, u := range list {
				authors := u.Authors
				if authors == nil {
					authors = []string{}
				}
				out.Items = append(out.Items, wire.HardcoverUnmatched{TitleID: u.TitleID.String(), Title: u.Title, Authors: authors})
			}
			return &bodyOut[wire.HardcoverUnmatchedList]{Body: out}, nil
		})
}
