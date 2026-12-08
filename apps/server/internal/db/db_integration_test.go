package db_test

import (
	"context"
	"io/fs"
	"slices"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/db"
	"github.com/deranjer/ebooker/apps/server/internal/testutil"
	"github.com/deranjer/ebooker/apps/server/migrations"
)

// latest is the number of application migrations shipped (ADR-0148: numbered from 1 with no gaps).
func latest(t *testing.T) int64 {
	t.Helper()
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations: %v %v", files, err)
	}
	return int64(len(files))
}

func TestFreshInitialization(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewDatabase(t)

	st, err := db.CheckSchema(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if st.Ready() || st.AppVersion != 0 || st.RiverOK {
		t.Fatalf("empty database must not be ready: %+v", st)
	}

	applied, err := db.MigrateUp(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{}
	for v := int64(1); v <= latest(t); v++ {
		want = append(want, v)
	}
	if !slices.Equal(applied, want) {
		t.Fatalf("applied %v, want %v", applied, want)
	}
	if st, err = db.CheckSchema(ctx, pool); err != nil || !st.Ready() || st.AppVersion != latest(t) || st.AppTarget != latest(t) {
		t.Fatalf("%+v %v", st, err)
	}
	var stateIndex bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('inspection_requests_state_idx') IS NOT NULL`).Scan(&stateIndex); err != nil || !stateIndex {
		t.Fatalf("init state index missing: %v %v", stateIndex, err)
	}
	// Idempotent re-run.
	if applied, err = db.MigrateUp(ctx, pool); err != nil || len(applied) != 0 {
		t.Fatalf("second run applied %v err %v", applied, err)
	}
}

// Servers starting together both migrate; the advisory lock makes one wait (ADR-0130).
func TestConcurrentMigrateUp(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewDatabase(t)

	const n = 3
	type result struct {
		applied []int64
		err     error
	}
	results := make(chan result, n)
	for range n {
		go func() {
			a, err := db.MigrateUp(ctx, pool)
			results <- result{a, err}
		}()
	}
	total := 0
	for range n {
		r := <-results
		if r.err != nil {
			t.Fatalf("concurrent migrate: %v", r.err)
		}
		total += len(r.applied)
	}
	if int64(total) != latest(t) {
		t.Fatalf("%d migrations applied across concurrent runs, want each of the %d once", total, latest(t))
	}
	if st, err := db.CheckSchema(ctx, pool); err != nil || !st.Ready() {
		t.Fatalf("%+v %v", st, err)
	}
	var held int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND granted AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&held); err != nil || held != 0 {
		t.Fatalf("advisory lock still held after migrating: %d %v", held, err)
	}
}

func TestMigrationRerunPreservesData(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewDatabase(t)

	if _, err := db.MigrateUp(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var id string
	err := pool.QueryRow(ctx, `INSERT INTO inspection_requests (request_key, source_path, state, outcome, attempts)
		VALUES ('k', '/media/a.m4b', 'failed', 'timeout', 3) RETURNING id::text`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inspection_results (request_id, completeness, duration_ms, format_name, result, tool_version)
		VALUES ($1, 'complete', 1000, 'mp3', '{"keep":true}', 'ffprobe-test')`, id); err != nil {
		t.Fatal(err)
	}

	// Init is already applied: rerunning must leave application data unchanged.
	if applied, err := db.MigrateUp(ctx, pool); err != nil || len(applied) != 0 {
		t.Fatalf("rerun applied %v err %v", applied, err)
	}
	if st, err := db.CheckSchema(ctx, pool); err != nil || !st.Ready() {
		t.Fatalf("%+v %v", st, err)
	}
	var path, outcome string
	var attempts int
	var kept bool
	if err := pool.QueryRow(ctx, `SELECT r.source_path, r.outcome, r.attempts, (x.result->>'keep')::bool
		FROM inspection_requests r JOIN inspection_results x ON x.request_id = r.id WHERE r.id = $1`, id).
		Scan(&path, &outcome, &attempts, &kept); err != nil {
		t.Fatal(err)
	}
	if path != "/media/a.m4b" || outcome != "timeout" || attempts != 3 || !kept {
		t.Fatalf("data changed by migration rerun: %s %s %d %v", path, outcome, attempts, kept)
	}
	var toolVersion *string
	if err := pool.QueryRow(ctx, `SELECT tool_version FROM inspection_results WHERE request_id=$1`, id).Scan(&toolVersion); err != nil || toolVersion == nil || *toolVersion != "ffprobe-test" {
		t.Fatalf("init provenance column should preserve its value: %v %v", toolVersion, err)
	}
}
