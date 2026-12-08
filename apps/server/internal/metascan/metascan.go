// Package metascan runs a full metadata scan (ADR-0133): every ebook edition and audiobook of the chosen libraries is
// looked up with the server's online sources, and the field rules decide what is stored. Only a match Auto-fill would
// accept is applied; the rest waits for an administrator.
package metascan

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/reading"
)

// Scheduler queues the work of a scan inside the transaction that creates it.
type Scheduler interface {
	ScheduleMetadataScan(ctx context.Context, tx pgx.Tx, scanID uuid.UUID) error
}

// Service starts, runs and reports full metadata scans.
type Service struct {
	Pool     *pgxpool.Pool
	Enricher *metadata.Enricher
	Reading  *reading.Service
	// Sched is nil in tests, which call Step themselves.
	Sched Scheduler
	Log   *slog.Logger
}

// Scan is one run, counted over the libraries the caller may see.
type Scan struct {
	ID          uuid.UUID
	State       string
	LibraryIDs  []uuid.UUID
	CreatedAt   time.Time
	FinishedAt  *time.Time
	Total       int
	Done        int
	Updated     int
	NeedsReview int
	NoMatch     int
	Failed      int
}

// Item is a book a scan could not settle by itself.
type Item struct {
	Kind      string
	SubjectID uuid.UUID
	TitleID   uuid.UUID
	LibraryID uuid.UUID
	Title     string
	Outcome   string
}

const batch = 5

// Start creates a scan of the libraries, which the caller has authorized. Only one scan runs at a time.
func (s *Service) Start(ctx context.Context, user uuid.UUID, libraries []uuid.UUID) (uuid.UUID, error) {
	if len(libraries) == 0 {
		return uuid.Nil, apperr.New(http.StatusConflict, "no_online_libraries", "No library you chose is allowed online lookup.")
	}
	settings, err := s.Enricher.GetSettings(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if len(settings.ProviderOrder) == 0 {
		return uuid.Nil, apperr.New(http.StatusConflict, "no_providers", "Turn on an online source first.")
	}
	var id uuid.UUID
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO metadata_scans (library_ids, created_by) VALUES ($1, $2) RETURNING id`, libraries, user).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO metadata_scan_items (scan_id, kind, subject_id, library_id, title_id)
			SELECT $1::uuid, 'edition', id, library_id, title_id FROM editions WHERE library_id = ANY($2)
			UNION ALL
			SELECT $1::uuid, 'recording', id, library_id, title_id FROM recordings WHERE library_id = ANY($2) AND tombstoned_at IS NULL`, id, libraries); err != nil {
			return err
		}
		if s.Sched == nil {
			return nil
		}
		return s.Sched.ScheduleMetadataScan(ctx, tx, id)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "metadata_scans_one_running" {
		return uuid.Nil, apperr.New(http.StatusConflict, "scan_active", "A metadata scan is already running.")
	}
	return id, err
}

// Step looks up the next few books of a scan. more is false once the scan is over.
func (s *Service) Step(ctx context.Context, scanID uuid.UUID) (more bool, err error) {
	for range batch {
		var kind string
		var subject, library uuid.UUID
		err := s.Pool.QueryRow(ctx, `SELECT i.kind, i.subject_id, i.library_id FROM metadata_scan_items i JOIN metadata_scans s ON s.id = i.scan_id
			WHERE i.scan_id = $1 AND s.state = 'running' AND i.outcome IS NULL ORDER BY i.library_id, i.title_id, i.kind, i.subject_id LIMIT 1`, scanID).
			Scan(&kind, &subject, &library)
		if errors.Is(err, pgx.ErrNoRows) {
			_, err = s.Pool.Exec(ctx, `UPDATE metadata_scans SET state = 'completed', finished_at = now() WHERE id = $1 AND state = 'running'`, scanID)
			return false, err
		}
		if err != nil {
			return true, err
		}
		outcome, changed, err := s.one(ctx, kind, subject, library)
		if ctx.Err() != nil {
			return true, ctx.Err() // the item stays pending and is done again
		}
		if err != nil {
			if s.Log != nil {
				s.Log.Warn("metadata scan item failed", "scan_id", scanID, "kind", kind, "id", subject, "error", err)
			}
			outcome, changed = "failed", nil
		}
		if changed == nil {
			changed = []string{}
		}
		if _, err := s.Pool.Exec(ctx, `UPDATE metadata_scan_items SET outcome = $4, changed = $5, done_at = now() WHERE scan_id = $1 AND kind = $2 AND subject_id = $3`,
			scanID, kind, subject, outcome, changed); err != nil {
			return true, err
		}
	}
	return true, nil
}

func (s *Service) one(ctx context.Context, kind string, id, library uuid.UUID) (string, []string, error) {
	query, language, err := s.query(ctx, kind, id)
	if errors.Is(err, apperr.ErrNotFound) {
		return "skipped", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(query.Title) == "" && query.ISBN == "" && query.ASIN == "" {
		return "no_match", nil, nil
	}
	res, err := s.Enricher.Search(ctx, library, query, metadata.SearchOptions{Audio: kind == "recording"})
	if err != nil {
		return "", nil, err
	}
	if !res.Enabled { // the library stopped being allowed online lookup while the scan ran
		return "skipped", nil, nil
	}
	accepted := metadata.AcceptedMatches(res, query, language)
	if len(accepted) == 0 {
		failed := false
		for _, r := range res.Results {
			if len(r.Candidates) > 0 {
				return "needs_review", nil, nil
			}
			failed = failed || r.Status == "unavailable"
		}
		if failed {
			return "failed", nil, nil
		}
		return "no_match", nil, nil
	}
	settings, err := s.Enricher.GetSettings(ctx)
	if err != nil {
		return "", nil, err
	}
	overrides, err := s.Enricher.LibraryRules(ctx, library)
	if err != nil {
		return "", nil, err
	}
	rules := metadata.WithOverrides(settings.Rules, overrides) // the book's library may override a field (ADR-0139)
	var changed []string
	if kind == "edition" {
		changed, err = s.Reading.ApplyScan(ctx, id, metadata.PickFields(rules, settings.ProviderOrder, accepted, metadata.EditionScanFields))
	} else {
		changed, err = s.Enricher.ApplyScan(ctx, id, metadata.PickFields(rules, settings.ProviderOrder, accepted, metadata.ScanFields))
	}
	if errors.Is(err, apperr.ErrNotFound) {
		return "skipped", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	if len(changed) == 0 {
		return "unchanged", nil, nil
	}
	return "updated", changed, nil
}

// query builds the lookup for one book: only its title, authors and ISBN (and an audiobook's ASIN) leave the server.
func (s *Service) query(ctx context.Context, kind string, id uuid.UUID) (metadata.Query, string, error) {
	if kind == "recording" {
		_, q, err := s.Enricher.RecordingQuery(ctx, id)
		return q, "", err
	}
	rep, err := s.Reading.MetadataReport(ctx, id)
	if err != nil {
		return metadata.Query{}, "", err
	}
	var q metadata.Query
	language := ""
	for _, f := range rep.Fields {
		if f.Cleared {
			continue
		}
		switch f.Field {
		case metadata.FieldTitle:
			_ = json.Unmarshal(f.Value.Raw, &q.Title)
		case metadata.FieldAuthors:
			_ = json.Unmarshal(f.Value.Raw, &q.Authors)
		case metadata.FieldISBN:
			var v string
			if json.Unmarshal(f.Value.Raw, &v) == nil {
				q.ISBN, _ = metadata.SplitIdentifier(v)
			}
		case metadata.FieldLanguage:
			_ = json.Unmarshal(f.Value.Raw, &language)
		}
	}
	return q, language, nil
}

// List returns the 20 newest scans that touch any of the libraries, newest first.
func (s *Service) List(ctx context.Context, libraries []uuid.UUID) ([]Scan, error) {
	rows, err := s.Pool.Query(ctx, `SELECT s.id, s.state, s.library_ids, s.created_at, s.finished_at,
			count(i.subject_id)::int, count(i.outcome)::int,
			(count(*) FILTER (WHERE i.outcome = 'updated'))::int, (count(*) FILTER (WHERE i.outcome = 'needs_review'))::int,
			(count(*) FILTER (WHERE i.outcome = 'no_match'))::int, (count(*) FILTER (WHERE i.outcome = 'failed'))::int
		FROM metadata_scans s LEFT JOIN metadata_scan_items i ON i.scan_id = s.id AND i.library_id = ANY($1)
		WHERE s.library_ids && $1 GROUP BY s.id ORDER BY s.created_at DESC, s.id LIMIT 20`, libraries)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Scan])
}

// Waiting returns the books of a scan that need a person: an uncertain match or a source that failed.
func (s *Service) Waiting(ctx context.Context, scanID uuid.UUID, libraries []uuid.UUID) ([]Item, error) {
	rows, err := s.Pool.Query(ctx, `SELECT i.kind, i.subject_id, i.title_id, i.library_id, t.title, i.outcome
		FROM metadata_scan_items i JOIN titles t ON t.id = i.title_id
		WHERE i.scan_id = $1 AND i.library_id = ANY($2) AND i.outcome IN ('needs_review', 'failed')
		ORDER BY i.outcome DESC, lower(t.title), i.subject_id LIMIT 500`, scanID, libraries)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Item])
}

// Cancel stops a running scan. The caller must manage every library it covers.
func (s *Service) Cancel(ctx context.Context, scanID uuid.UUID, libraries []uuid.UUID) error {
	var covered bool
	err := s.Pool.QueryRow(ctx, `SELECT library_ids <@ $2 FROM metadata_scans WHERE id = $1`, scanID, libraries).Scan(&covered)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !covered {
		return apperr.ErrAccessDenied
	}
	_, err = s.Pool.Exec(ctx, `UPDATE metadata_scans SET state = 'cancelled', finished_at = now() WHERE id = $1 AND state = 'running'`, scanID)
	return err
}
