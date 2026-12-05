package webreader

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	on  bool
	err error
}

func (f *fakeStore) GetWebReaderEnabled(context.Context) (bool, error) { return f.on, f.err }
func (f *fakeStore) SetWebReaderEnabled(_ context.Context, on bool) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	f.on = on
	return on, nil
}

func TestOperatorCeilingAndAdministratorSetting(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		ceiling, stored, want bool
	}{{true, true, true}, {true, false, false}, {false, true, false}, {false, false, false}} {
		st := &fakeStore{on: c.stored}
		s := NewWithStore(st, c.ceiling)
		if got := s.Enabled(ctx); got != c.want {
			t.Fatalf("ceiling=%v stored=%v: %v", c.ceiling, c.stored, got)
		}
		set, err := s.Settings(ctx)
		if err != nil || set.LockedOff == c.ceiling || set.Enabled != c.stored || set.Effective != c.want {
			t.Fatalf("settings %+v %v", set, err)
		}
	}
	// The administrator cannot lift the operator's ceiling (ADR-0131).
	s := NewWithStore(&fakeStore{on: false}, false)
	set, err := s.Set(ctx, true)
	if err != nil || !set.Enabled || set.Effective || !set.LockedOff || s.Enabled(ctx) {
		t.Fatalf("locked off: %+v %v", set, err)
	}
}

func TestChangesApplyAtOnceAndFailuresCountAsOff(t *testing.T) {
	ctx := context.Background()
	st := &fakeStore{on: true}
	s := NewWithStore(st, true)
	if !s.Enabled(ctx) {
		t.Fatal("on")
	}
	if _, err := s.Set(ctx, false); err != nil || s.Enabled(ctx) {
		t.Fatal("a change through this process applies at once")
	}
	// Another process changes the stored value: seen once the short cache expires.
	now := time.Now()
	s.now = func() time.Time { return now }
	st.on = true
	s.hasRead = false
	if !s.Enabled(ctx) {
		t.Fatal("fresh read")
	}
	st.on = false
	if !s.Enabled(ctx) {
		t.Fatal("cached within the window")
	}
	now = now.Add(cacheFor + time.Second)
	if s.Enabled(ctx) {
		t.Fatal("re-read after the window")
	}
	st.err = errors.New("db down")
	now = now.Add(cacheFor + time.Second)
	if s.Enabled(ctx) {
		t.Fatal("an unreadable setting counts as off")
	}
	if _, err := s.Settings(ctx); err == nil {
		t.Fatal("settings error")
	}
}
