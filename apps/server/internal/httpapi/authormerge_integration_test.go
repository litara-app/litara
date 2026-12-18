package httpapi_test

import (
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/catalog"
	"github.com/deranjer/ebooker/apps/server/internal/reading"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0144: "Last, First" and spacing variants are one author, imports store "First Last", and an administrator can
// merge authors, forget a merged name and see likely duplicates. A merge renames the books (ADR-0186).
func TestAuthorNormalizationAndMerging(t *testing.T) {
	r := newReadingEnv(t)
	e := r.e
	epub(t, filepath.Join(r.root, "F", "one.epub"), "Fleet One", "Campbell, Jack", "978-0-306-40615-7")
	epub(t, filepath.Join(r.root, "F", "two.epub"), "Fleet Two", "Jack Campbell", "978-1-56619-909-4")
	epub(t, filepath.Join(r.root, "F", "short.epub"), "Short Stories", "J. Campbell", "978-0-13-468599-1")
	epub(t, filepath.Join(r.root, "O", "other.epub"), "Other Campbell", "John Campbell", "978-0-596-52068-7")
	epub(t, filepath.Join(r.root, "T", "a.epub"), "Rings", "J.R.R. Tolkien", "978-0-262-03384-8")
	epub(t, filepath.Join(r.root, "T", "b.epub"), "Hobbit", "J. R. R. Tolkien", "978-0-14-044913-6")
	scanTwice(t, e, r.admin, r.lib)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var stored []string
	if err := e.Pool.QueryRow(t.Context(), `SELECT authors FROM titles WHERE title = 'Fleet One'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored, []string{"Jack Campbell"}) {
		t.Fatalf("an imported \"Last, First\" name is stored as %v", stored)
	}
	// Metadata stored before this change keeps its spelling; it must still group.
	exec(`UPDATE titles SET authors = ARRAY['Campbell, Jack'] WHERE title = 'Fleet One'`)

	authors := func(q string) map[string]int64 {
		t.Helper()
		var out wire.DirectoryAuthors
		resp := e.Do("GET", "/authors?size=200&q="+url.QueryEscape(q), r.userA, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("authors: %d %s", resp.StatusCode, resp.Body)
		}
		resp.JSON(t, &out)
		got := map[string]int64{}
		for _, a := range out.Items {
			got[a.Name] = a.Titles
		}
		return got
	}
	same := func(got, want map[string]int64) bool {
		if len(got) != len(want) {
			return false
		}
		for k, v := range want {
			if got[k] != v {
				return false
			}
		}
		return true
	}
	if got := authors("campbell"); !same(got, map[string]int64{"Jack Campbell": 2, "J. Campbell": 1, "John Campbell": 1}) {
		t.Fatalf("campbells: %v", got)
	}
	if got := authors("Campbell, J"); !same(got, map[string]int64{"Jack Campbell": 2}) {
		t.Fatalf("a search matches any spelling of the author: %v", got)
	}
	if got := authors("tolkien"); len(got) != 1 || (got["J.R.R. Tolkien"] != 2 && got["J. R. R. Tolkien"] != 2) {
		t.Fatalf("initials with and without spaces: %v", got)
	}
	byAuthor := func(name string) int64 {
		t.Helper()
		var out struct {
			Total int64 `json:"total"`
		}
		resp := e.Do("POST", "/titles/search", r.userA, map[string]any{"filter": map[string]any{"type": "rule", "field": "author", "operator": "is", "value": []string{name}}})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("search: %d %s", resp.StatusCode, resp.Body)
		}
		resp.JSON(t, &out)
		return out.Total
	}
	if n := byAuthor("Campbell, Jack"); n != 2 {
		t.Fatalf("author is \"Campbell, Jack\": %d", n)
	}

	q := func(name string) string { return "?name=" + url.QueryEscape(name) }
	details := func(name string) wire.DirectoryDetails {
		t.Helper()
		var out wire.DirectoryDetails
		resp := e.Do("GET", "/authors/details"+q(name), r.admin, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("details %s: %d %s", name, resp.StatusCode, resp.Body)
		}
		resp.JSON(t, &out)
		return out
	}
	setField := func(name, field, value string) {
		t.Helper()
		d := details(name)
		resp := e.Do("PATCH", "/authors/details"+q(name), r.admin, map[string]any{"operationId": uuid.NewString(), "baseRevision": d.Revision,
			"changes": []map[string]any{{"field": field, "action": "set", "value": value}}})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("set %s: %d %s", field, resp.StatusCode, resp.Body)
		}
	}
	fieldOf := func(d wire.DirectoryDetails, field string) string {
		for _, f := range d.Fields {
			if f.Field == field {
				return string(f.Value.Raw)
			}
		}
		return ""
	}
	if d := details("campbell,   jack"); d.Name != "Jack Campbell" {
		t.Fatalf("details by another spelling: %+v", d)
	}

	// Suggestions: an initial and a comma form are likely the same person; another first name is not.
	dups := func(token, name string) (wire.AuthorDuplicates, int) {
		var out wire.AuthorDuplicates
		resp := e.Do("GET", "/authors/duplicates"+q(name), token, nil)
		if resp.StatusCode == http.StatusOK {
			resp.JSON(t, &out)
		}
		return out, resp.StatusCode
	}
	if d, code := dups(r.admin, "Jack Campbell"); code != http.StatusOK || len(d.Items) != 1 || d.Items[0].Name != "J. Campbell" || d.Items[0].Titles != 1 {
		t.Fatalf("duplicates: %d %+v", code, d)
	}
	if _, code := dups(r.userA, "Jack Campbell"); code != http.StatusForbidden {
		t.Fatalf("member duplicates: %d", code)
	}

	merge := func(token, from, into string) (wire.DirectoryDetails, int) {
		var out wire.DirectoryDetails
		resp := e.Do("POST", "/authors/merge", token, map[string]any{"operationId": uuid.NewString(), "from": from, "into": into})
		if resp.StatusCode == http.StatusOK {
			resp.JSON(t, &out)
		}
		return out, resp.StatusCode
	}
	unmerge := func(name string) (wire.DirectoryDetails, int) {
		var out wire.DirectoryDetails
		resp := e.Do("POST", "/authors/unmerge", r.admin, map[string]any{"operationId": uuid.NewString(), "name": name})
		if resp.StatusCode == http.StatusOK {
			resp.JSON(t, &out)
		}
		return out, resp.StatusCode
	}
	if _, code := merge(r.userA, "J. Campbell", "Jack Campbell"); code != http.StatusForbidden {
		t.Fatalf("member merge: %d", code)
	}
	if _, code := merge(r.admin, "Campbell, Jack", "jack campbell"); code != http.StatusUnprocessableEntity {
		t.Fatalf("merge into itself: %d", code)
	}
	if _, code := merge(r.admin, "Nobody Here", "Jack Campbell"); code != http.StatusNotFound {
		t.Fatalf("merge an unknown author: %d", code)
	}

	// The merged author's details fill only what the target lacks.
	setField("J. Campbell", "introduction", "Wrote short stories.")
	setField("J. Campbell", "biography", "Short biography.")
	setField("Jack Campbell", "biography", "Long biography.")
	d, code := merge(r.admin, "J. Campbell", "Jack Campbell")
	if code != http.StatusOK || d.Name != "Jack Campbell" || !slices.Equal(d.MergedNames, []string{"J. Campbell"}) ||
		fieldOf(d, "introduction") != `"Wrote short stories."` || fieldOf(d, "biography") != `"Long biography."` {
		t.Fatalf("merge: %d %+v", code, d)
	}
	if got := authors("campbell"); !same(got, map[string]int64{"Jack Campbell": 3, "John Campbell": 1}) {
		t.Fatalf("after merge: %v", got)
	}
	if n := byAuthor("J. Campbell"); n != 3 {
		t.Fatalf("author is a merged name: %d", n)
	}
	if d := details("J. Campbell"); d.Name != "Jack Campbell" {
		t.Fatalf("a merged name opens its author: %+v", d)
	}
	if _, code := merge(r.admin, "J. Campbell", "John Campbell"); code != http.StatusOK {
		// "J. Campbell" now names Jack Campbell, so this merges Jack Campbell into John Campbell.
		t.Fatalf("merge a merged author's name: %d", code)
	}
	if got := authors("campbell"); !same(got, map[string]int64{"John Campbell": 4}) {
		t.Fatalf("aliases follow their author: %v", got)
	}
	if d := details("John Campbell"); !slices.Equal(d.MergedNames, []string{"J. Campbell", "Jack Campbell"}) {
		t.Fatalf("merged names: %+v", d.MergedNames)
	}

	// The books themselves now list the author they were merged into (ADR-0186), as an edit on the book and its file.
	stored = nil
	if err := e.Pool.QueryRow(t.Context(), `SELECT authors FROM titles WHERE title = 'Short Stories'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored, []string{"John Campbell"}) {
		t.Fatalf("a merge renames the book's author: %v", stored)
	}
	var edits int
	if err := e.Pool.QueryRow(t.Context(), `SELECT count(*) FROM edition_metadata_values v JOIN editions ed ON ed.id = v.edition_id JOIN titles t ON t.id = ed.title_id
		WHERE t.title IN ('Short Stories', 'Fleet One', 'Fleet Two') AND v.field = 'authors' AND v.source = 'user' AND v.value = '["John Campbell"]'::jsonb`).Scan(&edits); err != nil {
		t.Fatal(err)
	}
	if edits != 3 {
		t.Fatalf("each file gets the new name as an edit: %d", edits)
	}

	// Forget stops the name from joining; books already renamed stay.
	if d, code := unmerge("Jack Campbell"); code != http.StatusOK || !slices.Equal(d.MergedNames, []string{"J. Campbell"}) {
		t.Fatalf("forget: %d %+v", code, d)
	}
	if got := authors("campbell"); !same(got, map[string]int64{"John Campbell": 4}) {
		t.Fatalf("after forget: %v", got)
	}
	if _, code := unmerge("Jack Campbell"); code != http.StatusNotFound && code != http.StatusUnprocessableEntity {
		t.Fatalf("forget twice: %d", code)
	}
	if _, code := unmerge("J. Campbell"); code != http.StatusOK {
		t.Fatalf("forget J.: %d", code)
	}
	epub(t, filepath.Join(r.root, "F", "three.epub"), "Fleet Three", "Campbell, J.", "978-0-321-76572-7")
	scanTwice(t, e, r.admin, r.lib)
	if got := authors("campbell"); !same(got, map[string]int64{"John Campbell": 4, "J. Campbell": 1}) {
		t.Fatalf("a forgotten name is its own author again: %v", got)
	}

	// A merge keeps co-authors in their places and covers books imported later.
	exec(`UPDATE titles SET authors = ARRAY['Ann Writer', 'J. Campbell', 'John Campbell'] WHERE title = 'Rings'`)
	if _, code := merge(r.admin, "J. Campbell", "John Campbell"); code != http.StatusOK {
		t.Fatalf("merge again: %d", code)
	}
	if err := e.Pool.QueryRow(t.Context(), `SELECT authors FROM titles WHERE title = 'Rings'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored, []string{"Ann Writer", "John Campbell"}) {
		t.Fatalf("co-authors keep their order and a name is listed once: %v", stored)
	}
	epub(t, filepath.Join(r.root, "F", "four.epub"), "Fleet Four", "J. Campbell", "978-0-596-00712-6")
	scanTwice(t, e, r.admin, r.lib)
	if err := e.Pool.QueryRow(t.Context(), `SELECT authors FROM titles WHERE title = 'Fleet Four'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored, []string{"John Campbell"}) {
		t.Fatalf("a later import is stored under the merged author: %v", stored)
	}
	if got := authors("campbell"); !same(got, map[string]int64{"John Campbell": 7}) {
		t.Fatalf("after the later import: %v", got)
	}

	// A book whose authors are locked keeps its spelling, and the remembered name still groups it.
	if _, code := unmerge("J. Campbell"); code != http.StatusOK {
		t.Fatalf("forget before lock test: %d", code)
	}
	epub(t, filepath.Join(r.root, "F", "five.epub"), "Fleet Five", "J. Campbell", "978-0-201-63361-0")
	scanTwice(t, e, r.admin, r.lib)
	exec(`INSERT INTO edition_metadata_values (edition_id, field, source, value, locked)
		SELECT ed.id, 'authors', 'user', '["J. Campbell"]'::jsonb, true FROM editions ed JOIN titles t ON t.id = ed.title_id WHERE t.title = 'Fleet Five'
		ON CONFLICT (edition_id, field, source) DO UPDATE SET locked = true`)
	if _, code := merge(r.admin, "J. Campbell", "John Campbell"); code != http.StatusOK {
		t.Fatalf("merge with a locked book: %d", code)
	}
	if err := e.Pool.QueryRow(t.Context(), `SELECT authors FROM titles WHERE title = 'Fleet Five'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored, []string{"J. Campbell"}) {
		t.Fatalf("a locked book keeps its author: %v", stored)
	}
	if got := authors("campbell"); !same(got, map[string]int64{"John Campbell": 8}) {
		t.Fatalf("a locked book is still grouped: %v", got)
	}
}

// ADR-0186: author merges made before books were rewritten get their books renamed once, at startup.
func TestRewriteEarlierAuthorMerges(t *testing.T) {
	r := newReadingEnv(t)
	e := r.e
	epub(t, filepath.Join(r.root, "P", "a.epub"), "Pen Book", "Pen Name", "978-0-306-40615-7")
	epub(t, filepath.Join(r.root, "P", "b.epub"), "Real Book", "Real Person", "978-1-56619-909-4")
	scanTwice(t, e, r.admin, r.lib)
	// A merge as ADR-0144 stored it: an alias with no spelling to write.
	if _, err := e.Pool.Exec(t.Context(), `INSERT INTO author_aliases (alias_key, alias_name, target_key) VALUES ('pen name', 'Pen Name', 'real person')`); err != nil {
		t.Fatal(err)
	}
	rd := reading.New(e.Pool, catalog.New(e.Pool, ""), nil)
	n, err := rd.RewriteEarlierAuthorMerges(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("rewrite: %d %v", n, err)
	}
	var stored []string
	if err := e.Pool.QueryRow(t.Context(), `SELECT authors FROM titles WHERE title = 'Pen Book'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored, []string{"Real Person"}) {
		t.Fatalf("the merged book is renamed: %v", stored)
	}
	var name string
	if err := e.Pool.QueryRow(t.Context(), `SELECT target_name FROM author_aliases WHERE alias_key = 'pen name'`).Scan(&name); err != nil || name != "Real Person" {
		t.Fatalf("spelling recorded: %q %v", name, err)
	}
	if n, err := rd.RewriteEarlierAuthorMerges(t.Context()); err != nil || n != 0 {
		t.Fatalf("second run: %d %v", n, err)
	}
}
