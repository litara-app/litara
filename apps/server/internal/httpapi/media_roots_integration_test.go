package httpapi_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/httpapi"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Originals are served from the media root and from each extra folder the
// operator allows, such as the Compose managed-library volume, and from nowhere
// else (ADR-0120).
func TestOriginalsServedOnlyFromAllowedMediaFolders(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// "library-other" shares its name's start with the allowed "library".
	allowed, refused := filepath.Join(parent, "library"), filepath.Join(parent, "library-other")
	e := apitest.New(t, apitest.Options{Cfg: httpapi.APIConfig{ExtraMediaRoots: []string{allowed}}})
	admin := e.Login(seed.AdminName, "cli").AccessToken

	library := func(name, root string) (string, []byte, []byte) {
		t.Helper()
		book := epub(t, filepath.Join(root, "book.epub"), name+" Book", "Ada Author", "")
		comic := writeZip(t, filepath.Join(root, "issue.cbz"), map[string]string{"1.png": pngPage(10, 10)})
		r := e.Do("POST", "/admin/libraries", admin, map[string]any{"name": name, "config": map[string]any{
			"mode": "managed", "rootPath": root, "followSymlinks": false, "writebackBackups": false, "providerOrder": []string{}}})
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("create: %d %s", r.StatusCode, r.Body)
		}
		var d wire.LibraryDetail
		r.JSON(t, &d)
		for _, user := range []string{e.Fix.AdminID.String(), e.Fix.UserAID.String()} {
			if r = e.Do("PUT", "/admin/users/"+user+"/libraries/"+d.Library.ID, admin, nil); r.StatusCode != http.StatusNoContent {
				t.Fatalf("grant: %d %s", r.StatusCode, r.Body)
			}
		}
		scanTwice(t, e, admin, d.Library.ID)
		return d.Library.ID, book, comic
	}
	editions := func(lib, tok string) map[string]wire.Edition {
		t.Helper()
		var eds wire.Editions
		e.Do("GET", "/editions?libraryId="+lib, tok, nil).JSON(t, &eds)
		byFormat := map[string]wire.Edition{}
		for _, ed := range eds.Items {
			byFormat[ed.File.Format] = ed
		}
		if len(byFormat) != 2 {
			t.Fatalf("scan did not list both books: %+v", eds)
		}
		return byFormat
	}

	user := e.Login(seed.UserAName, "phone").AccessToken
	inLib, book, comic := library("Allowed", allowed)
	outLib, _, _ := library("Refused", refused)

	// Allowed extra folder: whole and partial reads return the original bytes.
	in := editions(inLib, user)
	for format, want := range map[string][]byte{"epub": book, "cbz": comic} {
		got := e.Do("GET", api(*in[format].File.ContentPath), user, nil)
		if got.StatusCode != http.StatusOK || !bytes.Equal(got.Body, want) {
			t.Fatalf("%s content: %d len=%d want %d", format, got.StatusCode, len(got.Body), len(want))
		}
	}
	if r := e.Do("GET", api(*in["epub"].File.ContentPath), user, nil, "Range", "bytes=0-3"); r.StatusCode != http.StatusPartialContent || !bytes.Equal(r.Body, book[:4]) {
		t.Fatalf("range: %d %q", r.StatusCode, r.Body)
	}
	// The media root itself still serves.
	seeded := e.Fix.Files["r1-f1"]
	if r := e.Do("GET", "/files/"+seeded.ID.String()+"/versions/"+seeded.Version.String()+"/content", user, nil, "Range", "bytes=0-3"); r.StatusCode != http.StatusPartialContent {
		t.Fatalf("media root content: %d %s", r.StatusCode, r.Body)
	}

	// Comic extraction opens the archive through the same rule.
	cbz := in["cbz"]
	if r := e.Do("POST", pagesPath(cbz), user, extraction(cbz.File.ContentVersion)); r.StatusCode != http.StatusAccepted {
		t.Fatalf("prepare: %d %s", r.StatusCode, r.Body)
	}
	e.RunQueued()
	if r := e.Do("GET", pagesPath(cbz)+"/0", user, nil); r.StatusCode != http.StatusOK {
		t.Fatalf("comic page: %d %s", r.StatusCode, r.Body)
	}

	// A folder outside the list is scanned and listed, but nothing in it is read back.
	out := editions(outLib, user)
	for _, ed := range out {
		if r := e.Do("GET", api(*ed.File.ContentPath), user, nil); r.StatusCode != http.StatusServiceUnavailable || r.Code() != "temporarily_unavailable" {
			t.Fatalf("%s outside the allowed folders: %d %s", ed.File.Format, r.StatusCode, r.Body)
		}
	}

	// KOReader digests: only the allowed files can be indexed.
	if _, err := e.Indexer.IndexPending(context.Background(), 200); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		editions map[string]wire.Edition
		want     int
	}{{in, 2}, {out, 0}} {
		var n int
		if err := e.Pool.QueryRow(context.Background(), "SELECT count(*) FROM koreader_digests WHERE file_id = ANY($1::uuid[])",
			[]string{c.editions["epub"].File.ID, c.editions["cbz"].File.ID}).Scan(&n); err != nil || n != c.want {
			t.Fatalf("digests: got %d want %d err %v", n, c.want, err)
		}
	}

	if _, err := os.Stat(filepath.Join(refused, "book.epub")); err != nil {
		t.Fatal("refusal must leave the file in place: ", err)
	}
}
