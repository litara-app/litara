package reading

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/authorname"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Merging authors (ADR-0144, ADR-0186). A merge gives the merged author's books the new name as an edit and remembers
// the old name (an alias), so books added later under it join and typed names (filters, follows) still find it.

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

// MergeAuthor makes w.From part of w.Into. The administrator must see both. Every book they can see that lists w.From
// lists w.Into in its place, as an edit (books whose authors are locked keep their spelling and are still grouped by
// the alias). Details the target lacks are copied from the merged author. Authors merged earlier into w.From move to
// w.Into.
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
		// Every book the administrator can see gets the new name as an edit on the book and on each file that names
		// the merged author (ADR-0186). The alias keeps grouping books left out (locked authors, libraries the
		// administrator cannot open) and maps books added later.
		if _, err := rewriteAuthorBooks(ctx, s, q, from.NameKey, into.Name, uuid.NullUUID{UUID: a.UserID, Valid: true}); err != nil {
			return nil, nil, err
		}
		if err := q.InsertAuthorAliasNamed(ctx, sqlcgen.InsertAuthorAliasNamedParams{AliasKey: from.NameKey, AliasName: from.Name, TargetKey: into.NameKey,
			TargetName: &into.Name, MergedBy: uuid.NullUUID{UUID: a.UserID, Valid: true}}); err != nil {
			return nil, nil, err
		}
		if err := q.RetargetAuthorAliasesNamed(ctx, sqlcgen.RetargetAuthorAliasesNamedParams{TargetKey: into.NameKey, TargetName: into.Name, OldKey: from.NameKey}); err != nil {
			return nil, nil, err
		}
		if err := q.MoveAuthorFollows(ctx, sqlcgen.MoveAuthorFollowsParams{TargetKey: into.NameKey, TargetName: into.Name, SourceKey: from.NameKey}); err != nil {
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

// UnmergeAuthor forgets a name merged into an author (ADR-0186): books added later under it are no longer renamed, and
// books left under it (locked ones) become their own author again. Books already renamed keep the new name. It returns
// the author the name had been merged into.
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

// rewriteAuthorBooks gives every title that lists the author key (its own names or names merged into it) the name into
// in the same place, as a user edit on the title and on each file whose authors name it. userID limits it to the
// titles that user can see; a NULL one means every title. A title whose authors are locked on any file is left alone.
// It returns how many titles changed.
func rewriteAuthorBooks(ctx context.Context, s *Service, q *sqlcgen.Queries, key, into string, userID uuid.NullUUID) (int, error) {
	titles, err := q.AuthorTitlesToMove(ctx, sqlcgen.AuthorTitlesToMoveParams{NameKey: key, IntoName: into, UserID: userID})
	if err != nil {
		return 0, err
	}
	moved := 0
	for _, t := range titles {
		locked, err := q.AuthorsFieldLocked(ctx, t.ID)
		if err != nil {
			return moved, err
		}
		if locked {
			continue
		}
		eds, err := q.TitleEditionIDs(ctx, t.ID)
		if err != nil {
			return moved, err
		}
		for _, e := range eds {
			rep, err := s.report(ctx, q, e, 0)
			if err != nil {
				return moved, err
			}
			var names []string
			for _, f := range rep.Fields {
				if f.Field == "authors" && !f.Cleared {
					_ = json.Unmarshal(f.Value.Raw, &names)
				}
			}
			if len(names) == 0 {
				continue
			}
			next, err := q.AuthorNamesReplace(ctx, sqlcgen.AuthorNamesReplaceParams{Names: names, NameKey: key, IntoName: into})
			if err != nil {
				return moved, err
			}
			if slices.Equal(next, names) {
				continue
			}
			if err := q.SetEditionAuthorsEdit(ctx, sqlcgen.SetEditionAuthorsEditParams{EditionID: e, Names: next}); err != nil {
				return moved, err
			}
			if err := q.BumpEdition(ctx, e); err != nil {
				return moved, err
			}
		}
		if slices.Equal(t.NewAuthors, t.Authors) {
			continue
		}
		if err := q.SetTitleAuthorsEdit(ctx, sqlcgen.SetTitleAuthorsEditParams{TitleID: t.ID, Names: t.NewAuthors}); err != nil {
			return moved, err
		}
		if err := q.SetTitleAuthors(ctx, sqlcgen.SetTitleAuthorsParams{ID: t.ID, Authors: t.NewAuthors}); err != nil {
			return moved, err
		}
		if err := q.BumpTitleMetadataRevision(ctx, t.ID); err != nil {
			return moved, err
		}
		moved++
	}
	return moved, nil
}

// RewriteEarlierAuthorMerges is the one-time fix for author merges made before ADR-0186, which only grouped names:
// their books get the name they were merged into as an edit, in the database only (files change only when written
// back). It runs at startup and does nothing once every merge has its spelling recorded.
func (s *Service) RewriteEarlierAuthorMerges(ctx context.Context) (int, error) {
	total := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		aliases, err := q.AuthorAliasesToRewrite(ctx)
		if err != nil {
			return err
		}
		for _, al := range aliases {
			name, err := q.AuthorTargetName(ctx, al.TargetKey)
			if err != nil {
				return err
			}
			if name == "" { // no book lists the author any more; keep the merged spelling for books added later
				name = authorname.Form(al.AliasName)
			}
			n, err := rewriteAuthorBooks(ctx, s, q, al.AliasKey, name, uuid.NullUUID{})
			if err != nil {
				return err
			}
			total += n
			if err := q.SetAuthorAliasTargetName(ctx, sqlcgen.SetAuthorAliasTargetNameParams{TargetName: name, AliasKey: al.AliasKey}); err != nil {
				return err
			}
		}
		return nil
	})
	return total, err
}
