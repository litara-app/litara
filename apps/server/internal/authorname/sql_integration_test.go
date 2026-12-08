package authorname

import (
	"context"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/testutil"
)

// TestSQLAgrees checks the init migration's author_name_form and author_match_key against Form and Key.
func TestSQLAgrees(t *testing.T) {
	pool := testutil.MigratedDatabase(t)
	ctx := context.Background()
	for _, c := range Cases {
		var form, key string
		if err := pool.QueryRow(ctx, `SELECT author_name_form($1), author_match_key($1)`, c.In).Scan(&form, &key); err != nil {
			t.Fatal(err)
		}
		if form != Form(c.In) || key != Key(c.In) {
			t.Errorf("%q: SQL gives %q / %q, Go %q / %q", c.In, form, key, Form(c.In), Key(c.In))
		}
	}
}
