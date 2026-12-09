package metadata_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/metadata"
)

// The reply is synthetic, written from Hardcover's published schema; no live request was made.
func TestHardcoverAuthorReleases(t *testing.T) {
	var vars map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Variables map[string]any `json:"variables"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		vars = body.Variables
		_, _ = w.Write([]byte(`{"data":{"books":[
{"id":9,"title":"Later Book","slug":"later","release_date":"2027-05-01","cached_image":{},"contributions":[{"author":{"name":"Ann Writer"}}],"book_series":[]},
{"id":7,"title":"Next Book","slug":"next","release_date":"2027-03-04","cached_image":{"url":"https://assets.example/7.jpg"},
 "contributions":[{"author":{"name":"Ann Writer"}},{"author":null}],
 "book_series":[{"position":2.5,"series":{"name":"Side"}},{"position":4,"series":{"name":"Main"}}]},
{"id":7,"title":"Next Book","slug":"next","release_date":"2027-03-04","cached_image":{},"contributions":[],"book_series":[]},
{"id":8,"title":"Year only","slug":"y","release_date":"2027","cached_image":{},"contributions":[],"book_series":[]}]}}`))
	}))
	t.Cleanup(srv.Close)
	p := metadata.Hardcover{HTTP: metadata.HTTP{BaseURL: srv.URL}, Token: "token"}

	got, err := p.AuthorReleases(context.Background(), []string{"Ann Writer"}, "2026-10-01")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(vars["names"], []any{"Ann Writer"}) || vars["from"] != "2026-10-01" {
		t.Fatalf("variables: %+v", vars)
	}
	want := []metadata.Release{
		{Provider: "hardcover", ID: "7", Title: "Next Book", Authors: []string{"Ann Writer"}, Released: "2027-03-04",
			CoverURL: "https://assets.example/7.jpg", PageURL: "https://hardcover.app/books/next", SeriesName: "Main", SeriesPosition: 4},
		{Provider: "hardcover", ID: "9", Title: "Later Book", Authors: []string{"Ann Writer"}, Released: "2027-05-01",
			PageURL: "https://hardcover.app/books/later"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("releases:\n got %+v\nwant %+v", got, want)
	}
	if none, err := p.AuthorReleases(context.Background(), nil, "2026-10-01"); err != nil || len(none) != 0 {
		t.Fatalf("no names: %+v %v", none, err)
	}
}
