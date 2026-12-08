package metadata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
)

// AcceptedMatches returns, per provider, the match a full scan may apply without review: the same test Auto-fill uses
// (ADR-0060, ADR-0087, ADR-0090), applied to each provider on its own so that field rules can choose between them.
func AcceptedMatches(out SearchOutcome, q Query, language string) map[string]Match {
	byID := false
	for _, r := range out.Results {
		for _, c := range r.Candidates {
			byID = byID || (r.Status == "ok" && c.ByIdentifier)
		}
	}
	got := map[string]Match{}
	for _, r := range out.Results {
		if r.Status != "ok" {
			continue
		}
		if len(r.Candidates) == 1 && r.Candidates[0].ByIdentifier && r.Candidates[0].Consistent {
			got[r.Provider] = r.Candidates[0].Match
			continue
		}
		if !out.TitleMatch || byID {
			continue
		}
		for _, c := range r.Candidates {
			if titleAuthorMatch(c.Match, q, language) {
				got[r.Provider] = c.Match
				break
			}
		}
	}
	return got
}

// Pick is the value a scan chose for one field, with the rule's mode.
type Pick struct {
	Raw  json.RawMessage
	Mode string
}

func emptyValue(raw json.RawMessage) bool {
	switch string(bytes.TrimSpace(raw)) {
	case "", "null", `""`, "[]":
		return true
	}
	return false
}

// PickFields chooses, for each field with a rule, the value of the first source in the rule's order that has one.
// A rule that names no sources uses the field's recommended order among the sources in serverOrder, which are the
// ones that are on (ADR-0141); allowed limits the fields to those the subject has.
func PickFields(rules []FieldRule, serverOrder []string, accepted map[string]Match, allowed []string) map[string]Pick {
	out := map[string]Pick{}
	for _, r := range rules {
		if r.Mode == ModeOff || !slices.Contains(allowed, r.Field) {
			continue
		}
		order := r.Providers
		if len(order) == 0 {
			order = DefaultOrder(r.Field, serverOrder)
		}
		for _, name := range order {
			if m, ok := accepted[name]; ok && !emptyValue(m.Fields[r.Field]) {
				out[r.Field] = Pick{Raw: m.Fields[r.Field], Mode: r.Mode}
				break
			}
		}
	}
	return out
}

// Decide says whether a scan stores a picked value over the current effective one, and under which source. A value
// that replaces one from the file or a sidecar is stored as "scan", so that a later file scan does not undo it
// (ADR-0133). A user edit, lock or deliberate clear is never replaced.
func Decide(cur Effective, has bool, p Pick) (string, bool) {
	if p.Mode == ModeOff {
		return "", false
	}
	if !has || cur.Source == SourceFilename {
		return SourceProvider, true
	}
	if cur.Source == SourceUser || cur.Cleared || cur.Locked || canonical(cur.Raw) == canonical(p.Raw) {
		return "", false
	}
	replaces := p.Mode == ModeReplaceOnline || p.Mode == ModeReplaceFile
	switch {
	case cur.Source == SourceProvider && replaces:
		return SourceProvider, true
	case cur.Source == SourceScan && replaces:
		return SourceScan, true
	case (cur.Source == SourceSidecar || cur.Source == SourceEmbedded) && p.Mode == ModeReplaceFile:
		return SourceScan, true
	}
	return "", false
}

// ApplyScan stores a full scan's picks on a recording as the rules allow, and returns the fields it changed. It reads
// the current values under the same lock a save takes, so an edit made while the lookup ran is respected (ADR-0047).
func (s *Service) ApplyScan(ctx context.Context, recID uuid.UUID, picks map[string]Pick) ([]string, error) {
	var changed []string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		changed = nil
		q := sqlcgen.New(tx)
		rec, err := q.GetRecordingRow(ctx, recID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockTitleMetadataRevision(ctx, rec.TitleID); err != nil {
			return err
		}
		eff, _, err := reportQ(ctx, q, rec)
		if err != nil {
			return err
		}
		for _, f := range ScanFields {
			p, ok := picks[f]
			if !ok || !Valid(f) || validate(f, p.Raw) != nil {
				continue
			}
			cur, has := eff[f]
			source, write := Decide(cur, has, p)
			if !write {
				continue
			}
			n, err := q.UpsertMetadataValue(ctx, sqlcgen.UpsertMetadataValueParams{SubjectKind: SubjectKind(f), SubjectID: subject(rec, f), Field: f, Source: source, Value: p.Raw})
			if err != nil {
				return err
			}
			if n > 0 {
				changed = append(changed, f)
			}
		}
		if len(changed) == 0 {
			return nil
		}
		if err := q.BumpTitleMetadataRevision(ctx, rec.TitleID); err != nil {
			return err
		}
		return applyQ(ctx, q, rec.ID)
	})
	return changed, err
}
