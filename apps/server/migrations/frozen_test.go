package migrations

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"testing"
)

// Applied migrations are never run again, so editing one changes nothing on a database that already has it and
// leaves that database behind (ADR-0148). These are the migrations already released; their bytes must not change.
// A schema change goes in a new numbered file. Do not update a hash here to make this test pass.
var frozen = map[string]string{
	"00001_init.sql": "63c2cb3952add3abadc8abd7220cbe142de3a831e69f9d6ca24f0206809e83a4",
}

func TestReleasedMigrationsAreUnchanged(t *testing.T) {
	for name, want := range frozen {
		b, err := FS.ReadFile(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// A Windows checkout may turn line endings into CRLF; that is not an edit.
		b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s was edited (sha256 %s). Released migrations are frozen (ADR-0148): revert it and put the change in a new numbered migration", name, got)
		}
	}
}

var migrationName = regexp.MustCompile(`^(\d{5})_[a-z0-9_]+\.sql$`)

// Migrations are numbered 00001, 00002, ... with no gaps or duplicates, so two branches that both add one collide in
// review instead of on a database.
func TestMigrationsAreNumberedInOrder(t *testing.T) {
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	next := 1
	for _, e := range entries {
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			t.Errorf("%s: name must be NNNNN_lower_snake.sql", e.Name())
			continue
		}
		if want := fmt.Sprintf("%05d", next); m[1] != want {
			t.Errorf("%s: expected number %s", e.Name(), want)
		}
		next++
	}
}
