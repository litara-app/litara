package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/deranjer/ebooker/apps/server/internal/db"
	"github.com/deranjer/ebooker/apps/server/internal/testutil"
	"github.com/deranjer/ebooker/apps/server/migrations"
)

// 00002 (agent access, ADR-0149) applies to a database made from the frozen baseline that already holds data
// (ADR-0148), and leaves that data alone.
func TestAgentAccessMigrationUpgradesABaselineDatabaseWithData(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewDatabase(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 1); err != nil {
		t.Fatal(err)
	}
	var userID string
	if err := pool.QueryRow(ctx, `INSERT INTO users (username_key, username, display_name, password_hash, is_admin)
		VALUES ('ada', 'ada', 'Ada', 'x', true) RETURNING id::text`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	applied, err := db.MigrateUp(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) == 0 || applied[0] != 2 {
		t.Fatalf("applied %v", applied)
	}
	var enabled bool
	var policies, users int
	if err := pool.QueryRow(ctx, `SELECT (SELECT enabled FROM agent_settings), (SELECT count(*) FROM agent_policy),
		(SELECT count(*) FROM users WHERE id = $1 AND is_admin)`, userID).Scan(&enabled, &policies, &users); err != nil {
		t.Fatal(err)
	}
	if enabled || policies != 9 || users != 1 {
		t.Fatalf("after upgrade: enabled=%v policies=%d users=%d", enabled, policies, users)
	}
}
