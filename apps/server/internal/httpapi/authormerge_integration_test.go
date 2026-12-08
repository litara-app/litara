package httpapi_test

import (
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0144: "Last, First" and spacing variants are one author, imports store "First Last", and an administrator can
// merge authors, undo a merge and see likely duplicates.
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

	// Undo restores only that name.
	if d, code := unmerge("Jack Campbell"); code != http.StatusOK || !slices.Equal(d.MergedNames, []string{"J. Campbell"}) {
		t.Fatalf("unmerge: %d %+v", code, d)
	}
	if got := authors("campbell"); !same(got, map[string]int64{"Jack Campbell": 2, "John Campbell": 2}) {
		t.Fatalf("after undo: %v", got)
	}
	if _, code := unmerge("Jack Campbell"); code != http.StatusUnprocessableEntity {
		t.Fatalf("undo twice: %d", code)
	}
	if d := details("Jack Campbell"); fieldOf(d, "biography") != `"Long biography."` || len(d.MergedNames) != 0 {
		t.Fatalf("restored details: %+v", d)
	}
	if _, code := unmerge("J. Campbell"); code != http.StatusOK {
		t.Fatalf("unmerge J.: %d", code)
	}
	if d := details("J. Campbell"); d.Name != "J. Campbell" || fieldOf(d, "biography") != `"Short biography."` {
		t.Fatalf("an undone author keeps its own details: %+v", d)
	}

	// A merge covers books imported later.
	if _, code := merge(r.admin, "J. Campbell", "Jack Campbell"); code != http.StatusOK {
		t.Fatalf("merge again: %d", code)
	}
	epub(t, filepath.Join(r.root, "F", "three.epub"), "Fleet Three", "Campbell, J.", "978-0-321-76572-7")
	scanTwice(t, e, r.admin, r.lib)
	if got := authors("campbell"); got["Jack Campbell"] != 4 {
		t.Fatalf("a later import joins the merged author: %v", got)
	}
}
