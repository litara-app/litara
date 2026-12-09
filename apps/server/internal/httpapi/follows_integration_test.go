package httpapi_test

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// fakeReleases answers author release requests from a fixed list.
type fakeReleases struct {
	*fakePeople
	releases []metadata.Release
	asked    [][]string
}

func (f *fakeReleases) AuthorReleases(_ context.Context, names []string, _ string) ([]metadata.Release, error) {
	if err := f.ask(); err != nil {
		return nil, err
	}
	f.asked = append(f.asked, names)
	return f.releases, nil
}

// ADR-0150 points 7 and 8: readers follow the authors and series they started, and any by hand; Coming soon lists
// new and announced books they lack; a followed book's release day sends one notice.
func TestFollowsAndComingSoon(t *testing.T) {
	rel := func(id, title, date, author, series string, n int) metadata.Release {
		return metadata.Release{Provider: "hardcover", ID: id, Title: title, Released: date, Authors: []string{author},
			PageURL: "https://hardcover.app/books/" + id, SeriesName: series, SeriesPosition: n}
	}
	hard := &fakeReleases{fakePeople: &fakePeople{name: metadata.ProviderHardcover}, releases: []metadata.Release{
		rel("1", "Road One", "2026-10-01", "Eve Writer", "Long Road", 1), // owned: never listed
		rel("2", "Fresh Book", "2026-11-01", "Eve Writer", "", 0),
		rel("3", "Road Three", "2027-02-01", "Eve Writer", "Long Road", 3),
		rel("4", "Today Book", "2026-11-13", "Eve Writer", "", 0),
		rel("5", "Quiet Book", "2027-01-10", "Zed Quiet", "", 0),
		rel("6", "Stranger", "2027-01-10", "Somebody Else", "", 0),
	}}
	r := newReadingEnvWith(t, apitest.Options{People: map[string]metadata.PeopleProvider{"hardcover": hard}})
	e := r.e
	epub(t, filepath.Join(r.root, "f", "1.epub"), "Road One", "Writer, Eve", "")
	epub(t, filepath.Join(r.root, "f", "2.epub"), "Hush", "Zed Quiet", "")
	scanTwice(t, e, r.admin, r.lib)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE titles SET series_name = 'Long Road', series_index = 1 WHERE title = 'Road One'`)
	ctx := t.Context()

	// Nothing is asked while no library has online lookups on.
	if n, err := e.Reading.CheckAuthorReleases(ctx); err != nil || n != 0 {
		t.Fatalf("lookups off: %d %v", n, err)
	}
	exec(`UPDATE library_config SET online_lookup = true WHERE library_id = $1`, r.lib)
	exec(`INSERT INTO metadata_settings (provider_order) VALUES ($1) ON CONFLICT (id) DO UPDATE SET provider_order = $1`, []string{"hardcover"})
	// One request covers every author; the library's "Last, First" name is sent as "First Last".
	if n, err := e.Reading.CheckAuthorReleases(ctx); err != nil || n != 1 || len(hard.asked) != 1 || !slices.Contains(hard.asked[0], "Eve Writer") {
		t.Fatalf("release check: %d %v %+v", n, err, hard.asked)
	}
	if n, _ := e.Reading.CheckAuthorReleases(ctx); n != 0 {
		t.Fatalf("asked again at once: %d", n)
	}

	coming := func(scope string) wire.ComingSoon {
		t.Helper()
		var c wire.ComingSoon
		e.Do("GET", "/releases?scope="+scope, r.userA, nil).JSON(t, &c)
		return c
	}
	titles := func(c wire.ComingSoon) []string {
		out := []string{}
		for _, it := range c.Items {
			out = append(out, it.Title)
		}
		return out
	}
	// Before reading anything, nothing is followed; every author shows everything not held.
	if c := coming("followed"); len(c.Items) != 0 || c.Following != 0 {
		t.Fatalf("nothing followed: %+v", c)
	}
	if got := titles(coming("all")); !slices.Equal(got, []string{"Fresh Book", "Today Book", "Quiet Book", "Road Three"}) {
		t.Fatalf("all: %v", got)
	}

	// Starting a book follows its author and series.
	exec(`INSERT INTO title_personal (user_id, title_id, started_at) SELECT $1, id, now() FROM titles WHERE title = 'Road One'`, e.Fix.UserAID)
	var follows wire.FollowList
	e.Do("GET", "/follows", r.userA, nil).JSON(t, &follows)
	if len(follows.Items) != 2 || follows.Items[0] != (wire.Follow{Kind: "author", Name: "Eve Writer", Following: true, Source: "started"}) ||
		follows.Items[1] != (wire.Follow{Kind: "series", Name: "Long Road", Following: true, Source: "started"}) {
		t.Fatalf("follows: %+v", follows)
	}
	c := coming("followed")
	if got := titles(c); !slices.Equal(got, []string{"Fresh Book", "Today Book", "Road Three"}) || c.Following != 2 {
		t.Fatalf("followed: %v %d", got, c.Following)
	}
	if c.Items[0].State != "new" || c.Items[2].State != "coming" || c.Items[2].SeriesNumber != 3 || !c.Items[0].Followed {
		t.Fatalf("items: %+v", c.Items)
	}
	// Another reader follows nothing.
	var other wire.ComingSoon
	e.Do("GET", "/releases", r.userB, nil).JSON(t, &other)
	if len(other.Items) != 0 {
		t.Fatalf("user B: %+v", other)
	}

	// Unfollowing the author keeps the series' book; following another author by hand adds theirs.
	set := func(kind, name string, follow bool) {
		t.Helper()
		resp := e.Do("POST", "/follows", r.userA, map[string]any{"kind": kind, "name": name, "follow": follow})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("set follow: %d %s", resp.StatusCode, resp.Body)
		}
	}
	set("author", "Eve Writer", false)
	set("author", "Zed Quiet", true)
	if got := titles(coming("followed")); !slices.Equal(got, []string{"Quiet Book", "Road Three"}) {
		t.Fatalf("after changes: %v", got)
	}
	if resp := e.Do("POST", "/follows", r.userA, map[string]any{"kind": "author", "name": "Nobody Here", "follow": true}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unseen author: %d", resp.StatusCode)
	}

	// Release day: one notice per book and reader, once.
	set("author", "Eve Writer", true)
	if n, err := e.Reading.SendReleaseNotices(ctx); err != nil || n != 1 {
		t.Fatalf("notices: %d %v", n, err)
	}
	if n, _ := e.Reading.SendReleaseNotices(ctx); n != 0 {
		t.Fatalf("sent twice: %d", n)
	}
	var title string
	if err := e.Pool.QueryRow(ctx, `SELECT title FROM notifications WHERE user_id = $1 AND source = 'system'`, e.Fix.UserAID).Scan(&title); err != nil || title != "Out today: Today Book" {
		t.Fatalf("notice: %q %v", title, err)
	}
}
