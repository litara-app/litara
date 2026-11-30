package accounts

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type libraryActivity struct {
	titles   int64
	scanning bool
}

// libraryActivity counts the titles in each library and says whether it is being scanned (ADR-0121). The caller passes
// libraries already limited to the person's grants. It counts the same holdings the title list shows, and stays cheap
// enough to ask every few seconds. Between a scan and the follow-up that adds what it found, the library still counts as
// being scanned. It reads River's job table for that, which is why it is not a generated query.
func (s *Service) libraryActivity(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]libraryActivity, error) {
	out := make(map[uuid.UUID]libraryActivity, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT l.id,
  (SELECT count(DISTINCT h.title_id) FROM title_holdings h WHERE h.library_id = l.id),
  EXISTS (SELECT 1 FROM scan_runs r WHERE r.library_id = l.id AND r.state IN ('queued', 'running'))
    OR EXISTS (SELECT 1 FROM river_job j WHERE j.kind = 'scan_recheck' AND j.state IN ('available', 'pending', 'retryable', 'running', 'scheduled')
               AND j.args ->> 'library_id' = l.id::text)
FROM unnest($1::uuid[]) AS l(id)`, ids)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	var a libraryActivity
	_, err = pgx.ForEachRow(rows, []any{&id, &a.titles, &a.scanning}, func() error {
		out[id] = a
		return nil
	})
	return out, err
}
