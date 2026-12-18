package reading

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/seriesname"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

func lockSeries(ctx context.Context, q *sqlcgen.Queries, keys ...string) error {
	sort.Strings(keys)
	for _, k := range keys {
		if err := q.EnsureDirectoryEntry(ctx, sqlcgen.EnsureDirectoryEntryParams{Kind: KindSeries, NameKey: k}); err != nil {
			return err
		}
		if _, err := q.LockDirectoryEntry(ctx, sqlcgen.LockDirectoryEntryParams{Kind: KindSeries, NameKey: k}); err != nil {
			return err
		}
	}
	return nil
}

// MergeSeries renames a series, or merges it into another one the caller can see (ADR-0185). Every title the caller
// can see in it gets the new name as an edit on every file, so a rescan keeps it and writing to disk can fix the
// files; a title whose series is locked on any file is left where it is. The old name is remembered, so a book added
// later under it joins the new series. The target keeps its own saved details and match; those it lacks are taken
// from the old series.
func (s *Service) MergeSeries(ctx context.Context, a Actor, w wire.SeriesMerge) (wire.SeriesMergeResult, error) {
	var out wire.SeriesMergeResult
	op, err := parseUUID("operationId", w.OperationID)
	if err != nil {
		return out, err
	}
	from, err := s.directoryName(ctx, a.UserID, KindSeries, w.From)
	if err != nil {
		return out, err
	}
	into := strings.Join(strings.Fields(w.Into), " ")
	if into == "" {
		return out, apperr.Validation("The new series name must not be empty.")
	}
	// A series the caller already has is written the way the library writes it.
	if n, err := s.directoryName(ctx, a.UserID, KindSeries, into); err == nil {
		into = n.Name
	} else if !errors.Is(err, apperr.ErrNotFound) {
		return out, err
	}
	intoKey := strings.ToLower(into)
	if into == from.Name {
		return out, apperr.Validation("The series already has this name.")
	}
	fp := fingerprint(http.MethodPost, "/series/merge", w)
	body, err := s.run(ctx, a, op, fp, func(q *sqlcgen.Queries) error {
		if from.NameKey == intoKey {
			return lockSeries(ctx, q, from.NameKey)
		}
		return lockSeries(ctx, q, from.NameKey, intoKey)
	}, func(q *sqlcgen.Queries) ([]byte, *apperr.Error, error) {
		res := wire.SeriesMergeResult{LockedTitles: []string{}}
		// Going back to a name merged away earlier makes it a series of its own again.
		if _, err := q.DeleteSeriesAlias(ctx, intoKey); err != nil {
			return nil, nil, err
		}
		titles, err := q.SeriesTitlesToMove(ctx, sqlcgen.SeriesTitlesToMoveParams{NameKey: from.NameKey, UserID: a.UserID})
		if err != nil {
			return nil, nil, err
		}
		for _, t := range titles {
			locked, err := q.SeriesFieldLocked(ctx, t.ID)
			if err != nil {
				return nil, nil, err
			}
			if locked {
				res.LockedTitles = append(res.LockedTitles, t.Title)
				continue
			}
			if err := q.SetTitleSeriesEdit(ctx, sqlcgen.SetTitleSeriesEditParams{TitleID: t.ID, Name: into}); err != nil {
				return nil, nil, err
			}
			if err := q.BumpTitleMetadataRevision(ctx, t.ID); err != nil {
				return nil, nil, err
			}
			eds, err := q.TitleEditionIDs(ctx, t.ID)
			if err != nil {
				return nil, nil, err
			}
			for _, e := range eds {
				if err := q.SetEditionSeriesEdit(ctx, sqlcgen.SetEditionSeriesEditParams{EditionID: e, Name: into}); err != nil {
					return nil, nil, err
				}
				if err := q.BumpEdition(ctx, e); err != nil {
					return nil, nil, err
				}
			}
			name := into
			if err := q.UpdateTitleFields(ctx, sqlcgen.UpdateTitleFieldsParams{ID: t.ID, Title: t.Title, Authors: t.Authors, SeriesName: &name, SeriesIndex: t.SeriesIndex}); err != nil {
				return nil, nil, err
			}
			res.Moved++
		}
		if err := q.MoveAlsoIn(ctx, sqlcgen.MoveAlsoInParams{FromKey: from.NameKey, IntoName: into}); err != nil {
			return nil, nil, err
		}
		if err := q.DropAlsoInEqualToMain(ctx); err != nil {
			return nil, nil, err
		}
		if from.NameKey != intoKey {
			by := uuid.NullUUID{UUID: a.UserID, Valid: true}
			if err := q.CopyMissingSeriesValues(ctx, sqlcgen.CopyMissingSeriesValuesParams{TargetKey: intoKey, SourceKey: from.NameKey, UpdatedBy: by}); err != nil {
				return nil, nil, err
			}
			if _, err := q.MoveSeriesMatch(ctx, sqlcgen.MoveSeriesMatchParams{TargetKey: intoKey, SourceKey: from.NameKey}); err != nil {
				return nil, nil, err
			}
			if err := q.MoveSeriesFollows(ctx, sqlcgen.MoveSeriesFollowsParams{TargetKey: intoKey, TargetName: into, SourceKey: from.NameKey}); err != nil {
				return nil, nil, err
			}
			// Only a series with every book moved is remembered as a name of the new one.
			if len(res.LockedTitles) == 0 {
				if err := q.UpsertSeriesAlias(ctx, sqlcgen.UpsertSeriesAliasParams{AliasKey: from.NameKey, AliasName: from.Name, TargetName: into, MergedBy: by}); err != nil {
					return nil, nil, err
				}
			}
			if err := q.RetargetSeriesAliases(ctx, sqlcgen.RetargetSeriesAliasesParams{TargetName: into, OldKey: from.NameKey}); err != nil {
				return nil, nil, err
			}
		}
		if err := q.BumpDirectoryEntry(ctx, sqlcgen.BumpDirectoryEntryParams{Kind: KindSeries, NameKey: intoKey}); err != nil {
			return nil, nil, err
		}
		rep, err := s.directoryReport(ctx, q, KindSeries, sqlcgen.DirectoryNameRow{Name: into, NameKey: intoKey})
		if err != nil {
			return nil, nil, err
		}
		res.Series = rep
		return wire.Raw(res), nil, nil
	})
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(body, &out)
}

// ForgetSeriesName stops a name merged into a series from joining it (ADR-0185). Books already moved stay.
func (s *Service) ForgetSeriesName(ctx context.Context, a Actor, series string, w wire.SeriesForget) (wire.DirectoryDetails, error) {
	var out wire.DirectoryDetails
	op, err := parseUUID("operationId", w.OperationID)
	if err != nil {
		return out, err
	}
	target, err := s.directoryName(ctx, a.UserID, KindSeries, series)
	if err != nil {
		return out, err
	}
	key := strings.ToLower(strings.Join(strings.Fields(w.Name), " "))
	fp := fingerprint(http.MethodPost, "/series/forget-name", w)
	body, err := s.run(ctx, a, op, fp, func(q *sqlcgen.Queries) error {
		return lockSeries(ctx, q, target.NameKey)
	}, func(q *sqlcgen.Queries) ([]byte, *apperr.Error, error) {
		aliases, err := q.ListSeriesAliases(ctx, target.NameKey)
		if err != nil {
			return nil, nil, err
		}
		found := false
		for _, al := range aliases {
			found = found || al.AliasKey == key
		}
		if !found {
			return nil, apperr.Validation("This name was not merged into this series."), nil
		}
		if _, err := q.DeleteSeriesAlias(ctx, key); err != nil {
			return nil, nil, err
		}
		if err := q.BumpDirectoryEntry(ctx, sqlcgen.BumpDirectoryEntryParams{Kind: KindSeries, NameKey: target.NameKey}); err != nil {
			return nil, nil, err
		}
		rep, err := s.directoryReport(ctx, q, KindSeries, target)
		return wire.Raw(rep), nil, err
	})
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(body, &out)
}

// SeriesDuplicates lists the series the caller can see whose names are likely another way of writing this one.
func (s *Service) SeriesDuplicates(ctx context.Context, userID uuid.UUID, name string) (wire.SeriesDuplicates, error) {
	out := wire.SeriesDuplicates{Items: []wire.SeriesDuplicate{}}
	n, err := s.directoryName(ctx, userID, KindSeries, name)
	if err != nil {
		return out, err
	}
	rows, err := s.q.SeriesKeys(ctx, userID)
	if err != nil {
		return out, dbErr(err)
	}
	for _, r := range rows {
		if r.NameKey != n.NameKey && seriesname.Similar(n.Name, r.Name) {
			out.Items = append(out.Items, wire.SeriesDuplicate{Name: r.Name, Titles: r.Titles})
		}
	}
	sort.Slice(out.Items, func(i, j int) bool {
		x, y := out.Items[i], out.Items[j]
		if x.Titles != y.Titles {
			return x.Titles > y.Titles
		}
		return strings.ToLower(x.Name) < strings.ToLower(y.Name)
	})
	if len(out.Items) > maxDuplicates {
		out.Items = out.Items[:maxDuplicates]
	}
	return out, nil
}
