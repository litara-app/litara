package accounts

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// First-run setup from the web app (ADR-0119). It creates the first administrator for someone who knows the setup
// password the operator put in the server's settings.

var (
	errSetupDisabled = apperr.New(http.StatusForbidden, "setup_disabled", "Web setup is off because no setup password is set on the server.")
	errSetupPassword = apperr.New(http.StatusForbidden, "setup_password_incorrect", "The setup password is not correct.")
	errSetupComplete = apperr.New(http.StatusConflict, "setup_complete", "This server already has an account.")
)

// setupThrottle is the failure-limit key for setup attempts. The NUL keeps it apart from every username.
const setupThrottle = "\x00setup"

// SetupNeeded reports whether the server has no account yet.
func (s *Service) SetupNeeded(ctx context.Context) (bool, error) {
	n, err := s.q.CountUsers(ctx)
	if err != nil {
		return false, unavailable(err)
	}
	return n == 0, nil
}

// SetupAdmin creates the first administrator. configured is the operator's setup password; empty keeps web setup off.
// A server that already has an account says so before looking at the password, so it cannot be probed afterwards.
func (s *Service) SetupAdmin(ctx context.Context, configured string, in wire.SetupAdmin) (wire.User, error) {
	needed, err := s.SetupNeeded(ctx)
	if err != nil {
		return wire.User{}, err
	}
	if !needed {
		return wire.User{}, errSetupComplete
	}
	if configured == "" {
		return wire.User{}, errSetupDisabled
	}
	if wait, ok := s.throttled(setupThrottle); ok {
		e := apperr.New(http.StatusTooManyRequests, "rate_limited", "Too many setup attempts; try again later.")
		e.RetryAfterSeconds = int(wait.Seconds()) + 1
		return wire.User{}, e
	}
	// Hashing first makes the comparison take the same time whatever the lengths are.
	want, got := sha256.Sum256([]byte(configured)), sha256.Sum256([]byte(in.SetupPassword))
	if subtle.ConstantTimeCompare(want[:], got[:]) != 1 {
		s.recordFailure(setupThrottle)
		return wire.User{}, errSetupPassword
	}
	u, err := s.Bootstrap(ctx, in.Username, in.DisplayName, in.Password) // atomic: only one first account can exist
	if errors.Is(err, ErrAlreadyInitialized) {
		return wire.User{}, errSetupComplete
	}
	if err != nil {
		return wire.User{}, err
	}
	s.clearFailures(setupThrottle)
	return u, nil
}
