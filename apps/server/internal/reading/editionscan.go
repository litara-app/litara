package reading

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ApplyScan stores a full metadata scan's picks on an edition as the field rules allow (ADR-0133), and returns the
// fields it changed. The current values are read under the edition's lock, so an edit made while the lookup ran is
// respected (ADR-0047).
func (s *Service) ApplyScan(ctx context.Context, id uuid.UUID, picks map[string]metadata.Pick) ([]string, error) {
	var changed []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		changed = nil
		q := sqlcgen.New(tx)
		ed, err := q.LockEdition(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrNotFound
		}
		if err != nil {
			return err
		}
		rep, err := s.report(ctx, q, id, ed.Revision)
		if err != nil {
			return err
		}
		eff := map[string]metadata.Effective{}
		for _, f := range rep.Fields {
			eff[f.Field] = metadata.Effective{Field: f.Field, Source: f.Source, Raw: f.Value.Raw, Cleared: f.Cleared, Locked: f.Locked}
		}
		for _, f := range editionFields {
			p, ok := picks[f]
			if !ok {
				continue
			}
			raw, err := editionValue(f, wire.EditionMetadataWrite{Value: wire.MetadataValue{Raw: p.Raw}})
			if err != nil {
				continue // a value the edition would not accept is skipped, never stored
			}
			p.Raw = raw
			cur, has := eff[f]
			source, write := metadata.Decide(cur, has, p)
			if !write {
				continue
			}
			if err := q.UpsertEditionMetadataValue(ctx, sqlcgen.UpsertEditionMetadataValueParams{EditionID: id, Field: f, Source: source, Value: raw}); err != nil {
				return err
			}
			changed = append(changed, f)
		}
		if len(changed) == 0 {
			return nil
		}
		if err := s.propagate(ctx, q, ed); err != nil {
			return err
		}
		return q.BumpEdition(ctx, id)
	})
	return changed, err
}
