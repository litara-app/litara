package db_test

import (
	"context"
	"database/sql"
	"os"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/deranjer/ebooker/apps/server/internal/db"
	"github.com/deranjer/ebooker/apps/server/internal/testutil"
	"github.com/deranjer/ebooker/apps/server/migrations"
)

// applyInit applies one copy of 00001_init.sql, recorded by Goose as version 1, as on a server that started from an
// image that had only that migration.
func applyInit(t *testing.T, pool *pgxpool.Pool, b []byte) {
	t.Helper()
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, fstest.MapFS{"00001_init.sql": {Data: b}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Up(context.Background()); err != nil {
		t.Fatalf("apply init: %v", err)
	}
}

func applyOldInit(t *testing.T, pool *pgxpool.Pool, fixture string) {
	t.Helper()
	b, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	applyInit(t, pool, b)
}

// baseline is a database with only the frozen 00001_init.sql applied: the schema the catch-up must reach.
func baseline(t *testing.T) *pgxpool.Pool {
	t.Helper()
	b, err := migrations.FS.ReadFile("00001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	pool := testutil.NewDatabase(t)
	applyInit(t, pool, b)
	return pool
}

// schemaSnapshot lists the application's columns, constraints, indexes, functions, views and triggers in the public
// schema. River's own objects are left out (River migrates them itself). Column order is not part of it: a column
// added by a later migration is last in its table.
func schemaSnapshot(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	const q = `
SELECT 'column ' || table_name || '.' || column_name || ' ' || udt_name || ' null=' || is_nullable || ' default=' || coalesce(column_default, '')
  FROM information_schema.columns WHERE table_schema = 'public'
UNION ALL
SELECT 'constraint ' || conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(c.oid)
  FROM pg_constraint c JOIN pg_namespace n ON n.oid = c.connamespace WHERE n.nspname = 'public'
UNION ALL
SELECT 'index ' || indexdef FROM pg_indexes WHERE schemaname = 'public'
UNION ALL
SELECT 'function ' || pg_get_functiondef(p.oid)
  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname = 'public' AND p.prokind = 'f'
UNION ALL
SELECT 'view ' || viewname || ' ' || definition FROM pg_views WHERE schemaname = 'public'
UNION ALL
SELECT 'trigger ' || pg_get_triggerdef(t.oid)
  FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE n.nspname = 'public' AND NOT t.tgisinternal`
	rows, err := pool.Query(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(s, "river_") {
			out = append(out, s)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func diffSnapshots(want, got []string) (missing, extra []string) {
	w := map[string]bool{}
	for _, s := range want {
		w[s] = true
	}
	g := map[string]bool{}
	for _, s := range got {
		g[s] = true
		if !w[s] {
			extra = append(extra, s)
		}
	}
	for _, s := range want {
		if !g[s] {
			missing = append(missing, s)
		}
	}
	return missing, extra
}

func requireSameSchema(t *testing.T, want, got *pgxpool.Pool, what string) {
	t.Helper()
	missing, extra := diffSnapshots(schemaSnapshot(t, want), schemaSnapshot(t, got))
	if len(missing)+len(extra) > 0 {
		t.Fatalf("%s differs from the frozen baseline\nmissing:\n  %s\nextra:\n  %s",
			what, strings.Join(missing, "\n  "), strings.Join(extra, "\n  "))
	}
}

// On a fresh install the catch-up changes nothing: every statement in it is already true of the baseline.
func TestCatchUpIsNoOpOnBaseline(t *testing.T) {
	fresh := testutil.NewDatabase(t)
	if _, err := db.MigrateUp(context.Background(), fresh); err != nil {
		t.Fatal(err)
	}
	requireSameSchema(t, baseline(t), fresh, "a fresh install")
}

// A database created by the first published image (2026-12-03) reaches exactly the baseline schema and keeps its
// data (ADR-0148).
func TestCatchUpFromFirstPublishedImage(t *testing.T) {
	ctx := context.Background()
	base := baseline(t)

	old := testutil.NewDatabase(t)
	applyOldInit(t, old, "testdata/init-2026-12-03.sql")
	if st, err := db.CheckSchema(ctx, old); err != nil || st.AppVersion != 1 || st.Ready() {
		t.Fatalf("old database should be at version 1 and not ready: %+v %v", st, err)
	}
	// Saved author details under the old lowercased-name key, and a podcast folder.
	if _, err := old.Exec(ctx, `
INSERT INTO directory_entries (kind, name_key, revision) VALUES ('author', 'campbell, jack', 3), ('series', 'lost fleet', 1);
INSERT INTO directory_values (kind, name_key, field, value) VALUES ('author', 'campbell, jack', 'bio', '"Writes space opera."');
INSERT INTO libraries (id, name, content) VALUES ('00000000-0000-0000-0000-0000000000a1', 'Pods', 'podcasts');`); err != nil {
		t.Fatal(err)
	}

	applied, err := db.MigrateUp(ctx, old)
	if err != nil {
		t.Fatalf("catch-up: %v", err)
	}
	if len(applied) != 1 || applied[0] != 2 {
		t.Fatalf("applied %v, want [2]", applied)
	}
	if st, err := db.CheckSchema(ctx, old); err != nil || !st.Ready() {
		t.Fatalf("not ready after catch-up: %+v %v", st, err)
	}

	requireSameSchema(t, base, old, "the upgraded database")

	var bio sql.NullString
	if err := old.QueryRow(ctx, `SELECT value #>> '{}' FROM directory_values WHERE kind = 'author' AND name_key = author_key('Campbell, Jack') AND field = 'bio'`).Scan(&bio); err != nil || bio.String != "Writes space opera." {
		t.Fatalf("author details not moved to the new key: %q %v", bio.String, err)
	}
	var stale, series int
	if err := old.QueryRow(ctx, `SELECT count(*) FILTER (WHERE name_key = 'campbell, jack'), count(*) FILTER (WHERE kind = 'series') FROM directory_entries`).Scan(&stale, &series); err != nil || stale != 0 || series != 1 {
		t.Fatalf("old author key left behind (%d) or series touched (%d): %v", stale, series, err)
	}
	var readerOn bool
	if err := old.QueryRow(ctx, `SELECT enabled FROM web_reader_settings`).Scan(&readerOn); err != nil || !readerOn {
		t.Fatalf("web reader setting row: %v %v", readerOn, err)
	}
}

// The catch-up refuses a database from before the first published image instead of half-upgrading it.
func TestCatchUpRefusesPrePublishedDatabase(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewDatabase(t)
	applyOldInit(t, pool, "testdata/init-2026-12-03.sql")
	if _, err := pool.Exec(ctx, `DROP TABLE podcast_episode_progress, podcast_episodes, podcasts`); err != nil {
		t.Fatal(err)
	}
	_, err := db.MigrateUp(ctx, pool)
	if err == nil || !strings.Contains(err.Error(), "cannot be upgraded") {
		t.Fatalf("want a refusal, got %v", err)
	}
	if st, _ := db.CheckSchema(ctx, pool); st.AppVersion != 1 {
		t.Fatalf("refused catch-up must leave version 1, got %d", st.AppVersion)
	}
}
