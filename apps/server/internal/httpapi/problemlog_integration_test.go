package httpapi_test

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *lockedBuf) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// A 422 the browser shows must be in the server log with the field that failed and the request ID. The upload here
// fails the way it did on a read-only container root: Go cannot spool the multipart body to the temporary folder.
func TestValidationFailuresAreLogged(t *testing.T) {
	var buf lockedBuf
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	defer slog.SetDefault(prev)

	e := apitest.New(t)
	admin := e.Login(seed.AdminName, "cli").AccessToken
	status(t, e.Do("PUT", "/admin/book-drop-settings", admin, wire.BookDropSettingsWrite{Enabled: true}), 200, "")
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	r := uploadToDrop(t, e, admin, map[string][]byte{"big.m4b": bytes.Repeat([]byte("x"), 1<<20)}, "big.m4b")
	status(t, r, 422, "validation_failed")
	var p struct {
		RequestID string `json:"requestId"`
	}
	r.JSON(t, &p)
	got := buf.String()
	for _, want := range []string{"level=WARN", "status=422", "operation=uploadToBookDrop", "cannot read multipart form", "request_id=" + p.RequestID} {
		if !strings.Contains(got, want) {
			t.Fatalf("log lacks %q:\n%s", want, got)
		}
	}
}
