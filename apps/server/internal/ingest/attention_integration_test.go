package ingest_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/ingest"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

func (e *env) attention() []wire.AttentionItem {
	e.t.Helper()
	out, err := e.scanner.Attention(context.Background(), []uuid.UUID{e.lib}, 0, 50)
	if err != nil {
		e.t.Fatal(err)
	}
	return out.Items
}

func (e *env) only(situation string) wire.AttentionItem {
	e.t.Helper()
	items := e.attention()
	if len(items) != 1 || items[0].Situation != situation {
		e.t.Fatalf("want one %s question: %+v", situation, items)
	}
	return items[0]
}

func (e *env) answer(item wire.AttentionItem, in ingest.Resolution) error {
	return e.resolve(uuid.MustParse(item.ID), in)
}

func paths(files []wire.AttentionFile) (out []string) {
	for _, f := range files {
		out = append(out, f.Path)
	}
	return
}

// ADR-0134: an order question names the files, takes paths containing spaces, and also works when the new file would
// join a recording that already exists.
func TestOrderQuestionCoversAnExistingRecording(t *testing.T) {
	e := newEnv(t)
	e.audio("My Book/Part 1.mp3", 440, "album", "My Book")
	e.settle()
	e.audio("My Book/the ending.mp3", 523, "album", "My Book")
	e.settle()
	item := e.only("audio_order")
	if item.Subject != "My Book" || len(item.Files) != 2 {
		t.Fatalf("names every file: %+v", item)
	}
	if err := e.answer(item, ingest.Resolution{Action: "order", Files: []string{"My Book/the ending.mp3", "My Book/Part 1.mp3"}}); err != nil {
		t.Fatal(err)
	}
	recs := e.recordings()
	if len(recs) != 1 || len(recs[0].Files) != 2 || recs[0].Files[0] != "My Book/the ending.mp3" {
		t.Fatalf("one recording in the chosen order: %+v", recs)
	}
	e.scan("manual", time.Minute)
	if len(e.attention()) != 0 {
		t.Fatal("the answer stands")
	}
}

func TestMixedAlbumsCanBeSeparated(t *testing.T) {
	e := newEnv(t)
	e.audio("Box/a 1.mp3", 440, "album", "First", "artist", "A")
	e.audio("Box/a 2.mp3", 466, "album", "First", "artist", "A")
	e.audio("Box/b 1.mp3", 523, "album", "Second", "artist", "A")
	e.settle()
	item := e.only("mixed_albums")
	if !item.CanSeparate || item.Files[0].Album != "First" {
		t.Fatalf("offers separation: %+v", item)
	}
	if err := e.answer(item, ingest.Resolution{Action: "separate"}); err != nil {
		t.Fatal(err)
	}
	if recs := e.recordings(); len(recs) != 2 {
		t.Fatalf("one per album: %+v", recs)
	}
	// A later file of an album extends that album's audiobook, and nothing is asked again.
	e.audio("Box/b 2.mp3", 587, "album", "Second", "artist", "A")
	e.settle()
	recs := e.recordings()
	if len(recs) != 2 || len(recs[0].Files)+len(recs[1].Files) != 4 || len(e.attention()) != 0 {
		t.Fatalf("extended: %+v %+v", recs, e.attention())
	}
}

func TestMixedAlbumsWithoutAnOrderCanStillBeOne(t *testing.T) {
	e := newEnv(t)
	e.audio("Odd/intro.mp3", 440, "album", "One")
	e.audio("Odd/outro.mp3", 523, "album", "Two")
	e.settle()
	item := e.only("mixed_albums")
	if err := e.answer(item, ingest.Resolution{Action: "group_as_one"}); errCode(err) != "ordering_unresolved" {
		t.Fatalf("no certain order: %v", err)
	}
	if err := e.answer(item, ingest.Resolution{Action: "group_as_one", Files: []string{"Odd/outro.mp3", "Odd/intro.mp3"}}); err != nil {
		t.Fatal(err)
	}
	if recs := e.recordings(); len(recs) != 1 || recs[0].Files[0] != "Odd/outro.mp3" {
		t.Fatalf("one recording in the chosen order: %+v", recs)
	}
}

func TestIgnoredQuestionReturnsOnlyWhenItsFilesChange(t *testing.T) {
	e := newEnv(t)
	e.audio("Odd/intro.mp3", 440, "album", "Odd")
	e.audio("Odd/outro.mp3", 523, "album", "Odd")
	e.settle()
	if err := e.answer(e.only("audio_order"), ingest.Resolution{Action: "ignore"}); err != nil {
		t.Fatal(err)
	}
	e.scan("manual", time.Minute)
	if len(e.attention()) != 0 || len(e.recordings()) != 0 {
		t.Fatalf("ignored changes nothing: %+v", e.attention())
	}
	e.audio("Odd/middle.mp3", 600, "album", "Odd")
	e.settle()
	if item := e.only("audio_order"); len(item.Files) != 3 {
		t.Fatalf("asked again about the new files: %+v", paths(item.Files))
	}
}

func TestSidecarQuestions(t *testing.T) {
	e := newEnv(t)
	e.write("Lost/metadata.opf", `<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Nobody</dc:title></metadata></package>`)
	e.audio("Pair/a 1.mp3", 440, "album", "First")
	e.audio("Pair/b 1.mp3", 523, "album", "Second")
	e.write("Pair/litara.json", `{"title":"From the sidecar"}`)
	e.settle()
	// Separate the folder first, so that two audiobooks could own its sidecar.
	for _, item := range e.attention() {
		if item.Situation == "mixed_albums" {
			if err := e.answer(item, ingest.Resolution{Action: "separate"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.scan("manual", time.Minute)
	var owner wire.AttentionItem
	for _, item := range e.attention() {
		switch item.Situation {
		case "sidecar_owner":
			owner = item
		case "sidecar_unowned":
			t.Fatalf("a details file that matches no book is not a question (ADR-0138): %+v", item)
		}
	}
	if owner.Subject != "Pair/litara.json" || len(owner.Books) != 2 {
		t.Fatalf("the ambiguous one is asked about: %+v", e.attention())
	}
	if err := e.answer(owner, ingest.Resolution{Action: "assign", RecordingID: uuid.NewString()}); errCode(err) != "validation_failed" {
		t.Fatalf("only offered books: %v", err)
	}
	chosen := owner.Books[1]
	if err := e.answer(owner, ingest.Resolution{Action: "assign", RecordingID: chosen.RecordingID}); err != nil {
		t.Fatal(err)
	}
	if title, _, _, _ := e.title(uuid.MustParse(chosen.RecordingID)); title != "From the sidecar" {
		t.Fatalf("the sidecar is read at once: %q", title)
	}
	e.scan("manual", time.Minute)
	if st, rec := e.assoc("Pair/litara.json"); st != "associated" || rec == nil || rec.String() != chosen.RecordingID || len(e.attention()) != 0 {
		t.Fatalf("both answers stand: %s %+v", st, e.attention())
	}
	// A deleted sidecar takes its question with it.
	e.write("Gone/metadata.opf", `<package/>`)
	e.scan("manual", time.Minute)
	if len(e.attention()) != 0 {
		t.Fatalf("an unmatched details file raises no question: %+v", e.attention())
	}
	_ = os.Remove(filepath.Join(e.root, "Gone", "metadata.opf"))
	e.scan("manual", time.Minute)
	if len(e.attention()) != 0 {
		t.Fatalf("closed: %+v", e.attention())
	}
}

func TestQuestionsNameBooksAndPaths(t *testing.T) {
	e := newEnv(t)
	e.audio("One/1.mp3", 440, "album", "Same Name", "artist", "Same Author")
	e.audio("Two/1.mp3", 523, "album", "Same Name", "artist", "Same Author")
	e.audio("Cues/1.mp3", 600, "album", "Cues")
	e.write("Cues/a.cue", cue("1.mp3", "A"))
	e.write("Cues/b.cue", cue("1.mp3", "B"))
	e.settle()
	var same, chapters wire.AttentionItem
	for _, item := range e.attention() {
		switch item.Situation {
		case "same_book":
			same = item
		case "chapter_lists":
			chapters = item
		}
	}
	if same.Book == nil || same.Book.Title != "Same Name" || len(same.Books) != 1 || same.Books[0].Formats[0] != "audiobook" {
		t.Fatalf("same book: %+v", same)
	}
	if chapters.Subject != "Cues" || len(chapters.ChapterLists) != 2 || chapters.ChapterLists[1].Chapters[0] != "Chapter B" {
		t.Fatalf("chapter lists: %+v", chapters)
	}
}

func TestMoveQuestionNamesPaths(t *testing.T) {
	e := newEnv(t)
	idA, _ := e.ambiguousMove()
	item := e.only("moved_file")
	if len(item.Files) != 2 || len(item.NewPaths) != 2 || item.Files[0].FileID != idA.String() {
		t.Fatalf("paths with their files: %+v", item)
	}
	if err := e.answer(item, ingest.Resolution{Action: "ignore"}); err != nil {
		t.Fatal(err)
	}
	e.scan("manual", time.Minute)
	if len(e.attention()) != 0 {
		t.Fatalf("ignored stays ignored: %+v", e.attention())
	}
}
