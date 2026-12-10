package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// fakeLibrary is a synthetic Hardcover library: one person's entries and reads, and editions by ISBN. It follows
// Hardcover's documented rules: a status of Currently Reading starts a read and Read finishes it.
type fakeLibrary struct {
	books   map[int64]*fakeEntry // by book id
	isbn    map[string][2]int64  // isbn -> edition id, book id
	pages   int
	nextID  int64
	calls   []string // operation names, in order
	changes []map[string]any
}

type fakeEntry struct {
	id     int64
	status int
	rating *float64
	reads  []*fakeRead
}

type fakeRead struct {
	id                int64
	started, finished *string
	progressPages     *int
}

func (l *fakeLibrary) op(q string) string {
	for _, name := range []string{"LitaraEditionByISBN", "LitaraUserBook", "LitaraAddBook", "LitaraUpdateBook", "LitaraAddRead", "LitaraUpdateRead"} {
		if strings.Contains(q, name) {
			return name
		}
	}
	return "unknown"
}

func (l *fakeLibrary) status(e *fakeEntry, s int) {
	today := "2026-12-10"
	switch {
	case s == 2 && (len(e.reads) == 0 || e.reads[len(e.reads)-1].finished != nil):
		l.nextID++
		e.reads = append(e.reads, &fakeRead{id: l.nextID, started: &today})
	case s == 3 && len(e.reads) > 0 && e.reads[len(e.reads)-1].finished == nil:
		e.reads[len(e.reads)-1].finished = &today
	case s == 3 && len(e.reads) == 0:
		l.nextID++
		e.reads = append(e.reads, &fakeRead{id: l.nextID, finished: &today})
	}
	e.status = s
}

func (l *fakeLibrary) serve(t *testing.T, w http.ResponseWriter, body []byte) {
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Errorf("graphql body: %v", err)
	}
	name := l.op(req.Query)
	l.calls = append(l.calls, name)
	v := req.Variables
	num := func(x any) int64 { f, _ := x.(float64); return int64(f) }
	reply := func(data any) { _ = json.NewEncoder(w).Encode(map[string]any{"data": data}) }
	entryByID := func(id int64) *fakeEntry {
		for _, e := range l.books {
			if e.id == id {
				return e
			}
		}
		return nil
	}
	readByID := func(id int64) *fakeRead {
		for _, e := range l.books {
			for _, r := range e.reads {
				if r.id == id {
					return r
				}
			}
		}
		return nil
	}
	switch name {
	case "LitaraEditionByISBN":
		var out []any
		for _, x := range v["isbns"].([]any) {
			if hit, ok := l.isbn[x.(string)]; ok {
				out = append(out, map[string]any{"id": hit[0], "book_id": hit[1]})
				break
			}
		}
		reply(map[string]any{"editions": out})
	case "LitaraUserBook":
		if num(v["user"]) != 42 {
			t.Errorf("user books of another account: %v", v["user"])
		}
		e := l.books[num(v["book"])]
		if e == nil {
			reply(map[string]any{"user_books": []any{}})
			return
		}
		var reads []any
		if n := len(e.reads); n > 0 {
			r := e.reads[n-1]
			reads = append(reads, map[string]any{"id": r.id, "started_at": r.started, "finished_at": r.finished, "edition": nil})
		}
		reply(map[string]any{"user_books": []any{map[string]any{"id": e.id, "status_id": e.status,
			"edition": map[string]any{"pages": l.pages, "audio_seconds": nil}, "book": nil, "user_book_reads": reads}}})
	case "LitaraAddBook":
		obj := v["object"].(map[string]any)
		l.changes = append(l.changes, map[string]any{"op": name, "object": obj})
		l.nextID++
		e := &fakeEntry{id: l.nextID}
		if r, ok := obj["rating"].(float64); ok {
			e.rating = &r
		}
		l.books[num(obj["book_id"])] = e
		l.status(e, int(num(obj["status_id"])))
		reply(map[string]any{"insert_user_book": map[string]any{"id": e.id, "error": nil}})
	case "LitaraUpdateBook":
		obj := v["object"].(map[string]any)
		l.changes = append(l.changes, map[string]any{"op": name, "id": num(v["id"]), "object": obj})
		e := entryByID(num(v["id"]))
		if r, ok := obj["rating"].(float64); ok {
			e.rating = &r
		}
		if s, ok := obj["status_id"]; ok {
			l.status(e, int(num(s)))
		}
		reply(map[string]any{"update_user_book": map[string]any{"id": e.id, "error": nil}})
	case "LitaraUpdateRead", "LitaraAddRead":
		read := v["read"].(map[string]any)
		l.changes = append(l.changes, map[string]any{"op": name, "id": num(v["id"]), "read": read})
		var r *fakeRead
		if name == "LitaraAddRead" {
			l.nextID++
			r = &fakeRead{id: l.nextID}
			e := entryByID(num(v["id"]))
			e.reads = append(e.reads, r)
		} else {
			r = readByID(num(v["id"]))
		}
		if s, ok := read["started_at"].(string); ok {
			r.started = &s
		}
		if s, ok := read["finished_at"].(string); ok {
			r.finished = &s
		}
		if p, ok := read["progress_pages"].(float64); ok {
			n := int(p)
			r.progressPages = &n
		}
		field := map[string]string{"LitaraUpdateRead": "update_user_book_read", "LitaraAddRead": "insert_user_book_read"}[name]
		reply(map[string]any{field: map[string]any{"id": r.id, "error": nil}})
	default:
		t.Errorf("unexpected graphql: %s", req.Query)
		w.WriteHeader(http.StatusBadRequest)
	}
}

func (l *fakeLibrary) take() []map[string]any {
	c := l.changes
	l.changes = nil
	return c
}

// ADR-0170: a person's reading goes to their own Hardcover account. Titles match by the edition's Hardcover id or
// an ISBN; only the kinds they turned on are sent, only when changed, and nothing is sent for anyone else.
func TestHardcoverPushSendsOnlyChosenChanges(t *testing.T) {
	r := newReadingEnvWith(t, apitest.Options{HardcoverClientID: "litara-public-client"})
	e := r.e
	lib := &fakeLibrary{books: map[int64]*fakeEntry{}, isbn: map[string][2]int64{"9780000000002": {77, 500}}, pages: 300, nextID: 1000}
	fake := &fakeHardcover{library: lib}
	srv := httptest.NewServer(fake.handler(t))
	defer srv.Close()
	e.Hardcover.OAuthBase, e.Hardcover.GraphQL, e.Hardcover.Pace = srv.URL+"/oauth2", srv.URL+"/v1/graphql", -1
	ctx := t.Context()
	userA := e.Fix.UserAID
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	newTitle := func(name string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := e.Pool.QueryRow(ctx, `INSERT INTO titles (title) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	// 1. The scanned book, with a Hardcover id, finished and rated.
	byID := uuid.MustParse(r.ed.TitleID)
	exec(`INSERT INTO edition_metadata_values (edition_id, field, source, value) VALUES ($1, 'hardcover_id', 'provider', '"1633"')`, r.ed.ID)
	exec(`INSERT INTO title_personal (user_id, title_id, rating_halves, started_at, finished_at, reading_status, reading_status_at)
		VALUES ($1, $2, 9, '2026-11-01T10:00:00Z', '2026-11-20T10:00:00Z', 'finished', now())`, userA, byID)
	// 2. A paper book found by ISBN, half read.
	byISBN := newTitle("Found by ISBN")
	copyID := uuid.New()
	exec(`INSERT INTO physical_copies (id, title_id, library_id, isbn, page_count) VALUES ($1, $2, $3, '978-0-00-000000-2', 400)`, copyID, byISBN, r.lib)
	exec(`INSERT INTO paper_reading_state (user_id, copy_id, status, page, changed_at) VALUES ($1, $2, 'reading', 200, now())`, userA, copyID)
	// 3. A rated book Hardcover does not know.
	unknown := newTitle("Not on Hardcover")
	exec(`INSERT INTO title_personal (user_id, title_id, rating_halves) VALUES ($1, $2, 6)`, userA, unknown)
	// Hardcover already has book 500 on Want to read.
	lib.books[500] = &fakeEntry{id: 900, status: 1}

	// Connect person A.
	a := r.userA
	if res := e.Do("POST", "/hardcover/sign-in", a, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("sign-in: %d %s", res.StatusCode, res.Body)
	}
	var acct wire.HardcoverAccount
	e.Do("POST", "/hardcover/sign-in/check", a, nil).JSON(t, &acct)
	if acct.State != "connected" {
		t.Fatalf("connect: %+v", acct)
	}

	// Nothing is sent while every choice is off.
	if res, err := e.Hardcover.Push(ctx, userA); err != nil || res.Sent != 0 || len(lib.calls) != 0 {
		t.Fatalf("all off: %+v %v %v", res, err, lib.calls)
	}

	// Status, dates and progress on; rating off.
	e.Do("PUT", "/hardcover/sync", a, wire.HardcoverSync{Push: wire.HardcoverPush{Status: true, Dates: true, Progress: true}})
	res, err := e.Hardcover.Push(ctx, userA)
	if err != nil || res.Sent != 2 || res.NotFound != 0 || res.Failed != 0 {
		rows, _ := e.Pool.Query(ctx, `SELECT coalesce(last_error, '') FROM hardcover_links`)
		for rows.Next() {
			var m string
			_ = rows.Scan(&m)
			t.Log(m)
		}
		t.Fatalf("first push: %+v %v", res, err)
	}
	changes := lib.take()
	var added, statusTo2, readDates, progress bool
	for _, c := range changes {
		switch c["op"] {
		case "LitaraAddBook":
			o := c["object"].(map[string]any)
			if o["book_id"] != float64(1633) || o["status_id"] != float64(3) || o["rating"] != nil {
				t.Fatalf("added entry: %v", o)
			}
			added = true
		case "LitaraUpdateBook":
			o := c["object"].(map[string]any)
			if c["id"] != int64(900) || o["status_id"] != float64(2) || o["rating"] != nil {
				t.Fatalf("status change: %v", c)
			}
			statusTo2 = true
		case "LitaraUpdateRead":
			rd := c["read"].(map[string]any)
			if rd["started_at"] == "2026-11-01" && rd["finished_at"] == "2026-11-20" {
				readDates = true
			}
			if rd["progress_pages"] == float64(150) { // 50% of Hardcover's 300 pages
				progress = true
			}
		default:
			t.Fatalf("unexpected change: %v", c)
		}
	}
	if !added || !statusTo2 || !readDates || !progress {
		t.Fatalf("changes: %v", changes)
	}
	if r := lib.books[1633].reads[0]; *r.started != "2026-11-01" || *r.finished != "2026-11-20" {
		t.Fatalf("read dates: %+v", r)
	}

	// Unchanged titles are not sent again, and the unknown one is not looked up again for a week.
	lib.calls = nil
	if res, err := e.Hardcover.Push(ctx, userA); err != nil || res.Sent != 0 || len(lib.calls) != 0 {
		t.Fatalf("second push: %+v %v %v", res, err, lib.calls)
	}

	// Turning rating on sends only the rating.
	e.Do("PUT", "/hardcover/sync", a, wire.HardcoverSync{Push: wire.HardcoverPush{Status: true, Dates: true, Progress: true, Rating: true}})
	if res, err := e.Hardcover.Push(ctx, userA); err != nil || res.Sent != 1 {
		t.Fatalf("rating push: %+v %v", res, err)
	}
	if c := lib.take(); len(c) != 1 || c[0]["op"] != "LitaraUpdateBook" || len(c[0]["object"].(map[string]any)) != 1 || c[0]["object"].(map[string]any)["rating"] != 4.5 {
		t.Fatalf("rating change: %v", c)
	}

	// The page shows the outcome and lists what Hardcover did not have.
	e.Do("GET", "/hardcover", a, nil).JSON(t, &acct)
	if l := acct.LastSync; l == nil || l.At == nil || l.Sent != 1 || l.Matched != 2 || l.NotFound != 1 || l.Error != nil {
		t.Fatalf("last sync: %+v", acct.LastSync)
	}
	var unmatched wire.HardcoverUnmatchedList
	e.Do("GET", "/hardcover/unmatched", a, nil).JSON(t, &unmatched)
	if len(unmatched.Items) != 1 || unmatched.Items[0].TitleID != unknown.String() {
		t.Fatalf("unmatched: %+v", unmatched)
	}
	// Another person has nothing connected and nothing unmatched.
	var none wire.HardcoverUnmatchedList
	e.Do("GET", "/hardcover/unmatched", r.userB, nil).JSON(t, &none)
	if len(none.Items) != 0 {
		t.Fatalf("person b unmatched: %+v", none)
	}
	if res := e.Do("POST", "/hardcover/push", r.userB, nil); res.StatusCode != http.StatusConflict {
		t.Fatalf("person b push: %d", res.StatusCode)
	}

	// Disconnecting forgets the matches.
	e.Do("DELETE", "/hardcover", a, nil)
	var links int
	if err := e.Pool.QueryRow(ctx, `SELECT count(*) FROM hardcover_links WHERE user_id = $1`, userA).Scan(&links); err != nil || links != 0 {
		t.Fatalf("links after disconnect: %d %v", links, err)
	}
	_ = time.Second
}
