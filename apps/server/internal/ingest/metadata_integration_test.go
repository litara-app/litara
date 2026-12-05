package ingest_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/metadata"
)

func (e *env) title(rec uuid.UUID) (title string, authors []string, series *string, narrators []string) {
	e.t.Helper()
	err := e.pool.QueryRow(context.Background(), `SELECT t.title, t.authors, t.series_name, r.narrators FROM recordings r JOIN titles t ON t.id=r.title_id WHERE r.id=$1`, rec).
		Scan(&title, &authors, &series, &narrators)
	if err != nil {
		e.t.Fatal(err)
	}
	return
}

func TestMetadataPrecedenceAcrossRescans(t *testing.T) {
	e := newEnv(t)
	e.audio("Book/1.mp3", 440, "album", "Embedded Title", "artist", "Embedded Author", "series", "Embedded Series")
	e.settle()
	rec := e.recordings()[0].ID
	if ti, au, se, _ := e.title(rec); ti != "Embedded Title" || len(au) != 1 || au[0] != "Embedded Author" || se == nil || *se != "Embedded Series" {
		t.Fatalf("embedded values: %q %v %v", ti, au, se)
	}

	// An associated sidecar outranks embedded tags.
	e.write("Book/litara.json", `{"title":"Sidecar Title","narrators":["Sidecar Narrator"]}`)
	e.scan("manual", time.Minute)
	ti, au, _, na := e.title(rec)
	if ti != "Sidecar Title" || len(na) != 1 || na[0] != "Sidecar Narrator" || au[0] != "Embedded Author" {
		t.Fatalf("sidecar over embedded, embedded still fills the rest: %q %v %v", ti, au, na)
	}

	// A protected edit and a protected clear outrank everything and survive rescans.
	ms := metadata.New(e.pool)
	if err := ms.SetUser(context.Background(), rec, "title", json.RawMessage(`"My Title"`)); err != nil {
		t.Fatal(err)
	}
	if err := ms.SetUser(context.Background(), rec, "series_name", nil); err != nil { // deliberate clear
		t.Fatal(err)
	}
	e.write("Book/litara.json", `{"title":"Changed Sidecar","series":{"name":"Sidecar Series"}}`)
	e.scan("manual", time.Minute)
	e.scan("manual", time.Minute)
	ti, _, se, _ := e.title(rec)
	if ti != "My Title" || se != nil {
		t.Fatalf("protected values must survive rescans: %q %v", ti, se)
	}
	rep, err := ms.Report(context.Background(), rec)
	if err != nil || !rep["series_name"].Cleared || len(rep["series_name"].Conflicts) != 2 || rep["title"].Source != "user" {
		t.Fatalf("provenance and suppressed conflicts are reported: %+v %v", rep, err)
	}

	// Removing the override lets the next source apply again.
	if err := ms.RemoveUser(context.Background(), rec, "title"); err != nil {
		t.Fatal(err)
	}
	if ti, _, _, _ := e.title(rec); ti != "Changed Sidecar" {
		t.Fatalf("after removing the override: %q", ti)
	}
	if err := ms.SetUser(context.Background(), rec, "title", nil); err == nil {
		t.Fatal("the title cannot be cleared")
	}
}
