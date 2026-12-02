package httpapi_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0124: a yearly goal in books, private to its account; ebooks, audiobooks and paper count, a title once a year.
func TestReadingGoalCountsEachBookOnceAYearAndIsPrivate(t *testing.T) {
	r := newReadingEnv(t)
	e := r.e
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	title := uuid.MustParse(r.ed.TitleID)
	// Two more titles with no files of their own are enough: only the histories are counted.
	newTitle := func(name string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := e.Pool.QueryRow(t.Context(), `INSERT INTO titles (title) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	second, third := newTitle("Goal second"), newTitle("Goal third")
	finish := func(user uuid.UUID, of uuid.UUID, edition uuid.UUID, event string, at time.Time) {
		t.Helper()
		if _, err := e.Pool.Exec(t.Context(), `INSERT INTO edition_history (user_id, title_id, edition_id, file_id, content_version, event, operation_id, captured_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, user, of, edition, uuid.New(), uuid.New(), event, uuid.New(), at); err != nil {
			t.Fatal(err)
		}
	}
	at := func(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, tokyo) }
	get := func(token string, year string, zone string) (wire.ReadingGoal, int) {
		var g wire.ReadingGoal
		resp := e.Do("GET", "/reading-goals/"+year+"?timeZone="+zone, token, nil)
		if resp.StatusCode == http.StatusOK {
			resp.JSON(t, &g)
		}
		return g, resp.StatusCode
	}
	completed := func(year, zone string) int64 {
		t.Helper()
		g, code := get(r.userA, year, zone)
		if code != http.StatusOK {
			t.Fatalf("get %s %s: %d", year, zone, code)
		}
		return g.Completed
	}

	if g, code := get(r.userA, "2026", "Asia/Tokyo"); code != 200 || g.Books != nil || g.Completed != 0 || g.Revision != "0" || g.ChangedAt != nil {
		t.Fatalf("no goal yet: %d %+v", code, g)
	}

	edition := uuid.MustParse(r.ed.ID)
	// The same title twice in a year counts once.
	finish(e.Fix.UserAID, title, edition, "manual_finish", at(2026, 2, 1, 12))
	finish(e.Fix.UserAID, title, edition, "manual_finish", at(2026, 6, 1, 12))
	if n := completed("2026", "Asia/Tokyo"); n != 1 {
		t.Fatalf("the same title twice: %d", n)
	}
	// Another account's finish is not counted.
	finish(e.Fix.UserBID, second, edition, "manual_finish", at(2026, 3, 1, 12))
	if n := completed("2026", "Asia/Tokyo"); n != 1 {
		t.Fatalf("another account's finish: %d", n)
	}
	// Shortly after midnight on 1 January in Tokyo is still the year before in UTC.
	newYear := at(2026, 1, 1, 1)
	finish(e.Fix.UserAID, second, edition, "manual_finish", newYear)
	if n := completed("2026", "Asia/Tokyo"); n != 2 {
		t.Fatalf("new year in tokyo: %d", n)
	}
	if n := completed("2025", "UTC"); n != 1 {
		t.Fatalf("the same moment in UTC: %d", n)
	}
	// Marked unfinished in a later year: the earlier year keeps its count.
	finish(e.Fix.UserAID, second, edition, "manual_unfinish", at(2027, 1, 5, 12))
	if n := completed("2026", "Asia/Tokyo"); n != 2 {
		t.Fatalf("unfinished in a later year: %d", n)
	}

	// Paper: finished then taken back in the same year does not count; finished again it does.
	copyID := uuid.New()
	var lib uuid.UUID
	if err := e.Pool.QueryRow(t.Context(), `SELECT id FROM libraries WHERE id = $1`, r.lib).Scan(&lib); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Pool.Exec(t.Context(), `INSERT INTO physical_copies (id, title_id, library_id) VALUES ($1, $2, $3)`,
		copyID, third, lib); err != nil {
		t.Fatal(err)
	}
	paper := func(event string, when time.Time) {
		t.Helper()
		if _, err := e.Pool.Exec(t.Context(), `INSERT INTO paper_history (user_id, title_id, copy_id, event, operation_id, captured_at)
			VALUES ($1, $2, $3, $4, $5, $6)`, e.Fix.UserAID, third, copyID, event, uuid.New(), when); err != nil {
			t.Fatal(err)
		}
	}
	paper("finished", at(2026, 4, 1, 12))
	paper("unfinished", at(2026, 4, 1, 13))
	if n := completed("2026", "Asia/Tokyo"); n != 2 {
		t.Fatalf("a finish taken back: %d", n)
	}
	paper("finished", at(2026, 5, 1, 12))
	if n := completed("2026", "Asia/Tokyo"); n != 3 {
		t.Fatalf("paper finished: %d", n)
	}

	// Setting, changing and removing the goal.
	put := func(token, base string, books *int64, op uuid.UUID) (wire.ReadingGoal, int) {
		var g wire.ReadingGoal
		resp := e.Do("PUT", "/reading-goals/2026?timeZone=Asia/Tokyo", token,
			wire.ReadingGoalWrite{OperationID: op.String(), BaseRevision: base, CapturedAt: "2026-06-01T00:00:00Z", Books: books})
		if resp.StatusCode == http.StatusOK {
			resp.JSON(t, &g)
		}
		return g, resp.StatusCode
	}
	n := func(v int64) *int64 { return &v }
	op := uuid.New()
	g, code := put(r.userA, "0", n(24), op)
	if code != 200 || g.Books == nil || *g.Books != 24 || g.Revision != "1" || g.Completed != 3 || g.ChangedAt == nil {
		t.Fatalf("set: %d %+v", code, g)
	}
	if again, code := put(r.userA, "0", n(24), op); code != 200 || again.Revision != "1" {
		t.Fatalf("replay: %d %+v", code, again)
	}
	if _, code := put(r.userA, "0", n(5), uuid.New()); code != http.StatusConflict {
		t.Fatalf("stale: %d", code)
	}
	if g, _ := get(r.userA, "2026", "Asia/Tokyo"); *g.Books != 24 {
		t.Fatalf("a refused change changed the goal: %+v", g)
	}
	if g, code := get(r.userB, "2026", "Asia/Tokyo"); code != 200 || g.Books != nil {
		t.Fatalf("another account sees the goal: %d %+v", code, g)
	}
	if g, code := put(r.userA, "1", nil, uuid.New()); code != 200 || g.Books != nil || g.Revision != "2" {
		t.Fatalf("remove: %d %+v", code, g)
	}
	if g, code := put(r.userA, "2", n(12), uuid.New()); code != 200 || *g.Books != 12 || g.Revision != "3" {
		t.Fatalf("set again: %d %+v", code, g)
	}

	for name, bad := range map[string]*int64{"zero": n(0), "too many": n(10001)} {
		if _, code := put(r.userA, "3", bad, uuid.New()); code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d", name, code)
		}
	}
	for name, q := range map[string][2]string{"bad zone": {"2026", "Mars/Olympus"}, "local zone": {"2026", "Local"}, "too early": {"1969", "UTC"}, "too late": {"2101", "UTC"}} {
		if _, code := get(r.userA, q[0], q[1]); code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d", name, code)
		}
	}
	if _, code := get("", "2026", "UTC"); code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", code)
	}
}
