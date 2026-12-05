// Package webreader decides whether the in-browser ebook and PDF reader is on (ADR-0131). The operator's
// LITARA_WEB_READER is a ceiling: when it is off the reader stays off whatever the administrator stores. When it is on,
// the administrator's stored setting decides. The comic reader is not covered.
package webreader

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
)

// cacheFor bounds how long a stored setting is reused before it is read again, so a change made through another
// server process applies within a few seconds. A change made through this process applies at once.
const cacheFor = 5 * time.Second

// Store reads and writes the administrator's setting.
type Store interface {
	GetWebReaderEnabled(ctx context.Context) (bool, error)
	SetWebReaderEnabled(ctx context.Context, enabled bool) (bool, error)
}

// Service combines the operator ceiling and the administrator setting.
type Service struct {
	store   Store
	ceiling bool
	now     func() time.Time

	mu      sync.Mutex
	stored  bool
	readAt  time.Time
	hasRead bool
}

// New returns a service. allowed is the operator ceiling (LITARA_WEB_READER=on).
func New(pool *pgxpool.Pool, allowed bool) *Service { return NewWithStore(sqlcgen.New(pool), allowed) }

// NewWithStore is New over any store (tests).
func NewWithStore(store Store, allowed bool) *Service {
	return &Service{store: store, ceiling: allowed, now: time.Now}
}

// Settings is what an administrator sees.
type Settings struct {
	// Enabled is the administrator's stored choice.
	Enabled bool
	// LockedOff is true when the operator has turned the reader off in server setup.
	LockedOff bool
	// Effective is whether the reader is on now.
	Effective bool
}

// Enabled reports whether the reader may be used now. Any failure to read the stored setting counts as off.
func (s *Service) Enabled(ctx context.Context) bool {
	if s == nil {
		return true
	}
	if !s.ceiling {
		return false
	}
	on, err := s.storedValue(ctx)
	return err == nil && on
}

// Settings returns the administrator view.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	on, err := s.storedValue(ctx)
	if err != nil {
		return Settings{}, apperr.ErrUnavailable
	}
	return Settings{Enabled: on, LockedOff: !s.ceiling, Effective: s.ceiling && on}, nil
}

// Set stores the administrator's choice. It is kept even while the operator ceiling is off, and applies once the
// ceiling is lifted.
func (s *Service) Set(ctx context.Context, on bool) (Settings, error) {
	v, err := s.store.SetWebReaderEnabled(ctx, on)
	if err != nil {
		return Settings{}, apperr.ErrUnavailable
	}
	s.mu.Lock()
	s.stored, s.readAt, s.hasRead = v, s.now(), true
	s.mu.Unlock()
	return Settings{Enabled: v, LockedOff: !s.ceiling, Effective: s.ceiling && v}, nil
}

func (s *Service) storedValue(ctx context.Context) (bool, error) {
	s.mu.Lock()
	if s.hasRead && s.now().Sub(s.readAt) < cacheFor {
		v := s.stored
		s.mu.Unlock()
		return v, nil
	}
	s.mu.Unlock()
	v, err := s.store.GetWebReaderEnabled(ctx)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	s.stored, s.readAt, s.hasRead = v, s.now(), true
	s.mu.Unlock()
	return v, nil
}
