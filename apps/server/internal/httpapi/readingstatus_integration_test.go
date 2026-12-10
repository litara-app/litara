package httpapi_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// A picked reading status (ADR-0163): it wins over the automatic one, reading after Want to read moves it on, finishing
// a re-read makes it Read, an older client's write keeps it, and smart-shelf filters see it.
func TestReadingStatusPickedAndAutomatic(t *testing.T) {
	r := newReadingEnv(t)
	e, title := r.e, r.ed.TitleID
	path := "/titles/" + title + "/personal"
	var p wire.TitlePersonal
	put := func(data map[string]any) {
		t.Helper()
		x := e.Do("PUT", path, r.userA, map[string]any{"operationId": uuid.NewString(), "baseRevision": p.Revision,
			"capturedAt": time.Now().UTC().Format(time.RFC3339), "data": data})
		if x.StatusCode != http.StatusOK {
			t.Fatalf("put %v: %d %s", data, x.StatusCode, x.Body)
		}
		p = wire.TitlePersonal{}
		x.JSON(t, &p)
	}
	// An absent pick decodes as nil only into a fresh value.
	reload := func() { t.Helper(); p = wire.TitlePersonal{}; e.Do("GET", path, r.userA, nil).JSON(t, &p) }
	listed := func(status string) bool {
		t.Helper()
		var rows wire.TitleRows
		x := e.Do("POST", "/titles/search", r.userA, map[string]any{"size": 200, "filter": map[string]any{"type": "group", "join": "AND",
			"rules": []any{map[string]any{"type": "rule", "field": "status", "operator": "is", "value": []string{status}}}}})
		if x.StatusCode != http.StatusOK {
			t.Fatalf("filter %s: %d %s", status, x.StatusCode, x.Body)
		}
		x.JSON(t, &rows)
		for _, it := range rows.Items {
			if it.ID == title {
				if it.Status != status {
					t.Fatalf("row status %q in a %q filter", it.Status, status)
				}
				return true
			}
		}
		return false
	}
	want := func(effective string, picked *string) {
		t.Helper()
		if p.ReadingStatus != effective || (picked == nil) != (p.Data.ReadingStatus == nil) || (picked != nil && *p.Data.ReadingStatus != *picked) {
			t.Fatalf("want %s (picked %v): %+v", effective, picked, p)
		}
		if !listed(effective) {
			t.Fatalf("not on a %q shelf", effective)
		}
	}
	str := func(s string) *string { return &s }

	reload()
	want("unread", nil)

	put(map[string]any{"ratingHalves": nil, "review": "", "startedAt": nil, "finishedAt": nil, "readingStatus": "want_to_read"})
	want("want_to_read", str("want_to_read"))
	if listed("unread") {
		t.Fatal("a Want to read title is still on an Unread shelf")
	}

	// A client that predates the field leaves it out; the pick stays.
	put(map[string]any{"ratingHalves": 8, "review": "", "startedAt": nil, "finishedAt": nil})
	want("want_to_read", str("want_to_read"))

	// Reading after the pick moves it on to Reading; the pick is kept but no longer shown.
	e.Clock.Advance(time.Second)
	if x := r.putPos(t, r.userA, r.posBody(uuid.NewString(), "0", r.ed.File.ContentVersion, r.cfi("/6/8!/4/2"))); x.StatusCode != 200 {
		t.Fatalf("position: %d %s", x.StatusCode, x.Body)
	}
	reload()
	want("reading", str("want_to_read"))

	// On hold stays through more reading.
	put(map[string]any{"ratingHalves": 8, "review": "", "startedAt": nil, "finishedAt": nil, "readingStatus": "on_hold"})
	if x := r.putPos(t, r.userA, r.posBody(uuid.NewString(), "1", r.ed.File.ContentVersion, r.cfi("/6/10!/4/2"))); x.StatusCode != 200 {
		t.Fatalf("position: %d %s", x.StatusCode, x.Body)
	}
	reload()
	want("on_hold", str("on_hold"))

	// Re-reading, then finishing, is Read.
	put(map[string]any{"ratingHalves": 8, "review": "", "startedAt": nil, "finishedAt": nil, "readingStatus": "rereading"})
	want("rereading", str("rereading"))
	e.Clock.Advance(time.Second)
	f := r.ed.File
	if fin := e.Do("PUT", "/editions/"+r.ed.ID+"/completion", r.userA, map[string]any{"operationId": uuid.NewString(), "baseRevision": "0",
		"fileId": f.ID, "contentVersion": f.ContentVersion, "event": "manual_finish", "capturedAt": time.Now().UTC().Format(time.RFC3339)}); fin.StatusCode != http.StatusOK {
		t.Fatalf("finish: %d %s", fin.StatusCode, fin.Body)
	}
	reload()
	want("finished", str("rereading"))

	// Abandoned beats the finish; automatic goes back to what reading says.
	put(map[string]any{"ratingHalves": 8, "review": "", "startedAt": nil, "finishedAt": nil, "readingStatus": "abandoned"})
	want("abandoned", str("abandoned"))
	put(map[string]any{"ratingHalves": 8, "review": "", "startedAt": nil, "finishedAt": nil, "readingStatus": "automatic"})
	want("finished", nil)

	// Another account's status is its own.
	var other wire.TitlePersonal
	e.Do("GET", path, r.admin, nil).JSON(t, &other)
	if other.ReadingStatus != "unread" || other.Data.ReadingStatus != nil {
		t.Fatalf("another account: %+v", other)
	}

	for _, bad := range []string{"skimmed", "read", ""} {
		x := e.Do("PUT", path, r.userA, map[string]any{"operationId": uuid.NewString(), "baseRevision": p.Revision,
			"capturedAt": time.Now().UTC().Format(time.RFC3339), "data": map[string]any{"ratingHalves": nil, "review": "", "startedAt": nil, "finishedAt": nil, "readingStatus": bad}})
		if x.StatusCode != http.StatusUnprocessableEntity && x.StatusCode != http.StatusBadRequest {
			t.Fatalf("%q accepted: %d %s", bad, x.StatusCode, x.Body)
		}
	}
	if x := e.Do("POST", "/titles/search", r.userA, map[string]any{"filter": map[string]any{"type": "group", "join": "AND",
		"rules": []any{map[string]any{"type": "rule", "field": "status", "operator": "is", "value": []string{"skimmed"}}}}}); x.StatusCode == http.StatusOK {
		t.Fatalf("an unknown status filter was accepted: %s", x.Body)
	}
}
