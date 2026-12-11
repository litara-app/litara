package httpapi_test

import (
	"path/filepath"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0176: library rows name the file formats of a title's recordings, so cover tags can say M4B or MP3, while
// formats keeps the single value audio.
func TestTitleRowsCarryAudioFormats(t *testing.T) {
	r := newReadingEnv(t)
	e := r.e
	epub(t, filepath.Join(r.root, "A", "one.epub"), "Only Ebook", "Ada Author", "978-0-306-40615-7")
	scanTwice(t, e, r.admin, r.lib)
	resp := e.Do("GET", "/titles?size=200", r.userA, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("list: %d %s", resp.StatusCode, resp.Body)
	}
	var out wire.TitleRows
	resp.JSON(t, &out)
	audio := 0
	for _, row := range out.Items {
		if row.AudioFormats == nil {
			t.Fatalf("%s: audioFormats is null", row.Title.Title)
		}
		if row.RecordingCount == 0 {
			if len(row.AudioFormats) != 0 {
				t.Fatalf("%s: no recording but audioFormats %v", row.Title.Title, row.AudioFormats)
			}
			continue
		}
		audio++
		if len(row.AudioFormats) == 0 {
			t.Fatalf("%s: a recording but no audioFormats", row.Title.Title)
		}
		for _, f := range row.AudioFormats {
			if f == "" || f == "audio" {
				t.Fatalf("%s: audioFormats %v", row.Title.Title, row.AudioFormats)
			}
		}
		hasAudio := false
		for _, f := range row.Formats {
			hasAudio = hasAudio || f == "audio"
		}
		if !hasAudio {
			t.Fatalf("%s: formats %v lost audio", row.Title.Title, row.Formats)
		}
	}
	if audio == 0 {
		t.Fatal("the fixture's audiobooks are missing from the list")
	}
}
