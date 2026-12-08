package reading

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/authorname"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Merging authors (ADR-0144). A merge stores an alias from one author's key to another's; book metadata is not changed.

const maxDuplicates = 5

func mergeChanged() *apperr.Error {
	return apperr.New(http.StatusConflict, "merge_stale", "These authors changed while merging; reload and try again.")
}

// lockAuthors takes the revision locks of the authors a merge touches, in key order so two merges cannot deadlock.
func lockAuthors(ctx context.Context, q *sqlcgen.Queries, keys ...string) error {
	sort.Strings(keys)
	for _, k := range keys {
		if err := q.EnsureDirectoryEntry(ctx, sqlcgen.EnsureDirectoryEntryParams{Kind: KindAuthor, NameKey: k}); err != nil {
			return err
		}
		if _, err := q.LockDirectoryEntry(ctx, sqlcgen.LockDirectoryEntryParams{Kind: KindAuthor, NameKey: k}); err != nil {
			return err
		}
	}
	return nil
}

func isAlias(ctx context.Context, q *sqlcgen.Queries, key string) (bool, error) {
	_, err := q.GetAuthorAlias(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// MergeAuthor makes w.From part of w.Into. The administrator must see both. Details the target lacks are copied from
// the merged author, whose own stay saved so that undoing the merge restores them. Authors merged earlier into w.From
// move to w.Into.
func (s *Service) MergeAuthor(ctx context.Context, a Actor, w wire.AuthorMerge) (wire.DirectoryDetails, error) {
	var out wire.DirectoryDetails
	op, err := parseUUID("operationId", w.OperationID)
	if err != nil {
		return out, err
	}
	from, err := s.directoryName(ctx, a.UserID, KindAuthor, w.From)
	if err != nil {
		return out, err
	}
	into, err := s.directoryName(ctx, a.UserID, KindAuthor, w.Into)
	if err != nil {
		return out, err
	}
	if from.NameKey == into.NameKey {
		return out, apperr.Validation("These names are already one author.")
	}
	fp := fingerprint(http.MethodPost, "/authors/merge", w)
	body, err := s.run(ctx, a, op, fp, func(q *sqlcgen.Queries) error {
		return lockAuthors(ctx, q, from.NameKey, into.NameKey)
	}, func(q *sqlcgen.Queries) ([]byte, *apperr.Error, error) {
		// A concurrent merge may have made either author an alias since they were looked up.
		for _, k := range []string{from.NameKey, into.NameKey} {
			if alias, err := isAlias(ctx, q, k); err != nil || alias {
				if err != nil {
					return nil, nil, err
				}
				return nil, mergeChanged(), nil
			}
		}
		if err := q.InsertAuthorAlias(ctx, sqlcgen.InsertAuthorAliasParams{AliasKey: from.NameKey, AliasName: from.Name, TargetKey: into.NameKey,
			MergedBy: uuid.NullUUID{UUID: a.UserID, Valid: true}}); err != nil {
			return nil, nil, err
		}
		if err := q.RetargetAuthorAliases(ctx, sqlcgen.RetargetAuthorAliasesParams{TargetKey: into.NameKey, OldKey: from.NameKey}); err != nil {
			return nil, nil, err
		}
		by := uuid.NullUUID{UUID: a.UserID, Valid: true}
		if err := q.CopyMissingAuthorValues(ctx, sqlcgen.CopyMissingAuthorValuesParams{TargetKey: into.NameKey, SourceKey: from.NameKey, UpdatedBy: by}); err != nil {
			return nil, nil, err
		}
		if err := q.CopyMissingAuthorPhoto(ctx, sqlcgen.CopyMissingAuthorPhotoParams{TargetKey: into.NameKey, SourceKey: from.NameKey, UpdatedBy: by}); err != nil {
			return nil, nil, err
		}
		if err := q.BumpDirectoryEntry(ctx, sqlcgen.BumpDirectoryEntryParams{Kind: KindAuthor, NameKey: into.NameKey}); err != nil {
			return nil, nil, err
		}
		rep, err := s.directoryReport(ctx, q, KindAuthor, into)
		return wire.Raw(rep), nil, err
	})
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(body, &out)
}

// UnmergeAuthor undoes the merge of one name, which becomes its own author again. It returns the author the name had
// been merged into.
func (s *Service) UnmergeAuthor(ctx context.Context, a Actor, w wire.AuthorUnmerge) (wire.DirectoryDetails, error) {
	var out wire.DirectoryDetails
	op, err := parseUUID("operationId", w.OperationID)
	if err != nil {
		return out, err
	}
	key, err := s.q.AuthorMatchKey(ctx, w.Name)
	if err != nil {
		return out, dbErr(err)
	}
	// The name resolves to the author it was merged into, which the administrator must see.
	target, err := s.directoryName(ctx, a.UserID, KindAuthor, w.Name)
	if err != nil {
		return out, err
	}
	if key == target.NameKey {
		return out, apperr.Validation("This name was not merged into another author.")
	}
	fp := fingerprint(http.MethodPost, "/authors/unmerge", w)
	body, err := s.run(ctx, a, op, fp, func(q *sqlcgen.Queries) error {
		return lockAuthors(ctx, q, target.NameKey)
	}, func(q *sqlcgen.Queries) ([]byte, *apperr.Error, error) {
		alias, err := q.GetAuthorAlias(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && alias.TargetKey != target.NameKey) {
			return nil, mergeChanged(), nil
		}
		if err != nil {
			return nil, nil, err
		}
		if _, err := q.DeleteAuthorAlias(ctx, key); err != nil {
			return nil, nil, err
		}
		if err := q.BumpDirectoryEntry(ctx, sqlcgen.BumpDirectoryEntryParams{Kind: KindAuthor, NameKey: target.NameKey}); err != nil {
			return nil, nil, err
		}
		rep, err := s.directoryReport(ctx, q, KindAuthor, target)
		return wire.Raw(rep), nil, err
	})
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(body, &out)
}

// AuthorDuplicates lists up to five authors the caller can see that are likely the same person as name, most titles
// first (ADR-0144).
func (s *Service) AuthorDuplicates(ctx context.Context, userID uuid.UUID, name string) (wire.AuthorDuplicates, error) {
	out := wire.AuthorDuplicates{Items: []wire.AuthorDuplicate{}}
	n, err := s.directoryName(ctx, userID, KindAuthor, name)
	if err != nil {
		return out, err
	}
	rows, err := s.q.AuthorKeys(ctx, userID)
	if err != nil {
		return out, dbErr(err)
	}
	for _, r := range rows {
		if r.NameKey != n.NameKey && authorname.Similar(n.NameKey, r.NameKey) {
			out.Items = append(out.Items, wire.AuthorDuplicate{Name: r.Name, Titles: r.Titles})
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
