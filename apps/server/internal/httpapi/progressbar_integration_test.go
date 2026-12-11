package httpapi_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0177: a title being read shows the end of the latest reading session on its cover, in the list and on the title
// page; a title not being read shows none; each person picks how a title read and heard at once is shown, and the
// administrator sets the default.
func TestCoverProgressBar(t *testing.T) {
	r := newReadingEnv(t)
	e := r.e
	title := r.ed.TitleID
	if x := e.Do("PUT", "/admin/users/"+e.Fix.UserBID.String()+"/libraries/"+r.lib, r.admin, nil); x.StatusCode != http.StatusNoContent {
		t.Fatalf("grant B: %d %s", x.StatusCode, x.Body)
	}

	progressOf := func(token string) (*wire.TitleProgress, *wire.TitleProgress) {
		t.Helper()
		var d wire.TitleDetail
		if x := e.Do("GET", "/titles/"+title, token, nil); x.StatusCode != http.StatusOK {
			t.Fatalf("title: %d %s", x.StatusCode, x.Body)
		} else {
			x.JSON(t, &d)
		}
		var rows wire.TitleRows
		e.Do("POST", "/titles/search", token, map[string]any{"page": 0, "size": 50}).JSON(t, &rows)
		for _, it := range rows.Items {
			if it.ID == title {
				return d.Progress, it.Progress
			}
		}
		t.Fatalf("title not in the list: %+v", rows)
		return nil, nil
	}

	if d, l := progressOf(r.userA); d != nil || l != nil {
		t.Fatalf("an unread title has no bar: %+v %+v", d, l)
	}

	// A session alone leaves the title unread; a saved place makes it Reading.
	now := e.Clock.Now().UTC().Truncate(time.Second)
	if x := e.Do("PUT", "/editions/"+r.ed.ID+"/reading-sessions/"+uuid.NewString(), r.userA, map[string]any{
		"startedAt": now.Add(-10 * time.Minute).Format(time.RFC3339), "endedAt": now.Format(time.RFC3339), "activeSeconds": 600, "startFraction": 0.1, "endFraction": 0.42}); x.StatusCode >= 300 {
		t.Fatalf("session: %d %s", x.StatusCode, x.Body)
	}
	if x := r.putPos(t, r.userA, r.posBody(uuid.NewString(), "0", r.ed.File.ContentVersion, r.cfi("/6/8!/4/2"))); x.StatusCode != http.StatusOK {
		t.Fatalf("position: %d %s", x.StatusCode, x.Body)
	}

	d, l := progressOf(r.userA)
	for _, p := range []*wire.TitleProgress{d, l} {
		if p == nil || len(p.Bars) != 1 || p.Bars[0].Medium != "ebook" || p.Bars[0].Fraction < 0.419 || p.Bars[0].Fraction > 0.421 || p.Ebook == nil || p.Audio != nil {
			t.Fatalf("reading bar: %+v", p)
		}
	}
	if d, l := progressOf(r.userB); d != nil || l != nil {
		t.Fatalf("another person's reading shows no bar: %+v %+v", d, l)
	}

	// Settings: default ahead; a person's choice wins; off hides the bar; back to the default.
	var s wire.ProgressBarSettings
	e.Do("GET", "/progress-bar", r.userA, nil).JSON(t, &s)
	if s.Default != "ahead" || s.Choice != "default" || s.Effective != "ahead" {
		t.Fatalf("initial settings: %+v", s)
	}
	if x := e.Do("PUT", "/admin/progress-bar", r.userA, map[string]any{"default": "both"}); x.StatusCode != http.StatusForbidden {
		t.Fatalf("member setting the default: %d, want 403", x.StatusCode)
	}
	e.Do("PUT", "/admin/progress-bar", r.admin, map[string]any{"default": "recent"}).JSON(t, &s)
	e.Do("GET", "/progress-bar", r.userA, nil).JSON(t, &s)
	if s.Default != "recent" || s.Effective != "recent" {
		t.Fatalf("after the admin default: %+v", s)
	}
	e.Do("PUT", "/progress-bar", r.userA, map[string]any{"choice": "off"}).JSON(t, &s)
	if s.Choice != "off" || s.Effective != "off" || s.Default != "recent" {
		t.Fatalf("own choice: %+v", s)
	}
	if d, l := progressOf(r.userA); d != nil || l != nil {
		t.Fatalf("off hides the bar: %+v %+v", d, l)
	}
	e.Do("PUT", "/progress-bar", r.userA, map[string]any{"choice": "default"}).JSON(t, &s)
	if s.Choice != "default" || s.Effective != "recent" {
		t.Fatalf("back to the default: %+v", s)
	}
	if x := e.Do("PUT", "/progress-bar", r.userA, map[string]any{"choice": "sideways"}); x.StatusCode != http.StatusUnprocessableEntity && x.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown choice: %d", x.StatusCode)
	}
}

// ADR-0177: an audiobook's bar is the saved place across all its files, over the whole length.
func TestCoverProgressBarAudio(t *testing.T) {
	e := apitest.New(t)
	c := newCase(t, e, seed.UserAName)
	if x := c.write(c.tok, "0", c.pos(1, 1000)); x.StatusCode != http.StatusOK {
		t.Fatalf("position: %d %s", x.StatusCode, x.Body)
	}
	var total, before int64
	for i, f := range c.snap.Files {
		total += *f.DurationMs
		if i < 1 {
			before += *f.DurationMs
		}
	}
	want := float64(before+1000) / float64(total)
	var d wire.TitleDetail
	e.Do("GET", "/titles/"+c.snap.TitleID, c.tok, nil).JSON(t, &d)
	p := d.Progress
	if p == nil || len(p.Bars) != 1 || p.Bars[0].Medium != "audio" || p.Bars[0].Fraction < want-0.0001 || p.Bars[0].Fraction > want+0.0001 {
		t.Fatalf("audio bar: %+v, want %.4f", p, want)
	}
}
