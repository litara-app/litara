package reading

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Automatic series matching (ADR-0150). A book stays in the one series its file names; a provider series is taken only
// when its name is that series' name. A book in several provider series (an umbrella and its sub-series) therefore
// matches the one the file names. Anything less certain waits for an administrator.

const (
	// SeriesMatchBatch is how many unmatched series one tick looks up.
	SeriesMatchBatch = 5
	// seriesMatchCost is the most provider calls one lookup makes: one per book searched and one for the series.
	seriesMatchCost = 5

	retryNoMatch     = 30
	retryUnavailable = 1
	retryConfirm     = 30
)

// Outcomes of an automatic lookup.
const (
	attemptMatched     = "matched"
	attemptConfirm     = "confirm"
	attemptNoMatch     = "no_match"
	attemptUnavailable = "unavailable"
	attemptDismissed   = "dismissed"
)

// seriesNameKey compares series names: letters and digits only, ignoring case and a leading "The".
func seriesNameKey(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.TrimPrefix(n, "the ")
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, n)
}

type matchCandidate struct {
	Provider string `json:"provider"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Books    int    `json:"books"` // how many of the books searched point at it
}

// lookupResult is what one provider said about a series' books.
type lookupResult struct {
	searched, failed int
	refs             []matchCandidate // every series the books point at, most books first
}

func (s *Service) lookupBookSeries(ctx context.Context, p metadata.PeopleProvider, books []sqlcgen.SeriesLookupBooksAnyRow) lookupResult {
	var out lookupResult
	index := map[string]int{}
	for _, b := range books {
		q := metadata.Query{Title: b.Title, Authors: b.Authors}
		q.ISBN, _ = metadata.SplitIdentifier(b.Isbn)
		refs, err := cached(s.online, strings.Join([]string{"book", p.Name(), q.ISBN, q.Title, strings.Join(q.Authors, ",")}, "\x00"), false,
			func() ([]metadata.SeriesRef, error) { return p.BookSeries(ctx, q) })
		if err != nil {
			out.failed++
			continue
		}
		out.searched++
		seen := map[string]bool{}
		for _, r := range refs {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			if i, ok := index[r.ID]; ok {
				out.refs[i].Books++
				continue
			}
			index[r.ID] = len(out.refs)
			out.refs = append(out.refs, matchCandidate{Provider: p.Name(), ID: r.ID, Name: r.Name, Books: 1})
		}
	}
	for i := 1; i < len(out.refs); i++ { // stable: most books first
		for j := i; j > 0 && out.refs[j].Books > out.refs[j-1].Books; j-- {
			out.refs[j], out.refs[j-1] = out.refs[j-1], out.refs[j]
		}
	}
	return out
}

// decideMatch picks the provider series to match, or says why none can be: exactly one series the books point at must
// carry the series' name, and at least two books (or every book, when there is only one) must point at it.
func decideMatch(name string, owned int64, refs []matchCandidate) (*matchCandidate, string) {
	key := seriesNameKey(name)
	var named []matchCandidate
	for _, r := range refs {
		if seriesNameKey(r.Name) == key {
			named = append(named, r)
		}
	}
	switch {
	case len(refs) == 0:
		return nil, "No online series lists these books."
	case len(named) == 0:
		return nil, "The books are in online series with other names."
	case len(named) > 1:
		return nil, "Several online series have this name."
	}
	need := 2
	if owned < 2 {
		need = 1
	}
	if named[0].Books < need {
		return nil, "Only one of the books searched is in the online series with this name."
	}
	return &named[0], ""
}

// autoMatchSeries looks one series up and stores the outcome.
func (s *Service) autoMatchSeries(ctx context.Context, name, key string) error {
	providers, err := s.q.SeriesProvidersAnywhere(ctx, key)
	if err != nil {
		return err
	}
	books, err := s.q.SeriesLookupBooksAny(ctx, key)
	if err != nil {
		return err
	}
	owned, err := s.q.CountSeriesBooks(ctx, key)
	if err != nil {
		return err
	}
	record := func(outcome, reason string, candidates []matchCandidate, retry int) error {
		raw, err := json.Marshal(candidates)
		if err != nil {
			return err
		}
		return s.q.RecordMatchAttempt(ctx, sqlcgen.RecordMatchAttemptParams{NameKey: key, Name: name, Outcome: outcome, Reason: reason,
			Candidates: raw, RetryDays: int32(retry)})
	}
	var all []matchCandidate
	reached := false
	// Providers are asked in the people order (Hardcover first), as a person's lookup is (ADR-0103).
	for _, providerName := range peopleOrder {
		p := s.online.Providers[providerName]
		if !slices.Contains(providers, providerName) || !metadata.Configured(p) {
			continue
		}
		res := s.lookupBookSeries(ctx, p, books)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if res.searched == 0 {
			continue
		}
		reached = true
		all = append(all, res.refs...)
		pick, _ := decideMatch(name, owned, res.refs)
		if pick == nil {
			continue
		}
		info, err := s.seriesInfo(ctx, p, pick.ID, false)
		if err != nil {
			if errors.Is(err, metadata.ErrNoSuchRecord) {
				continue
			}
			return record(attemptUnavailable, "The provider could not be reached.", all, retryUnavailable)
		}
		if err := s.storeAutoMatch(ctx, key, name, p.Name(), info); err != nil {
			return err
		}
		return record(attemptMatched, "", []matchCandidate{*pick}, 0)
	}
	if !reached {
		return record(attemptUnavailable, "No enabled provider could be reached.", nil, retryUnavailable)
	}
	_, reason := decideMatch(name, owned, all)
	if len(all) == 0 {
		return record(attemptNoMatch, reason, nil, retryNoMatch)
	}
	return record(attemptConfirm, reason, all[:min(len(all), 5)], retryConfirm)
}

// storeAutoMatch records a match made without a person, with the provider's books, and fills series fields that have
// no value yet. A saved or locked value is never changed.
func (s *Service) storeAutoMatch(ctx context.Context, key, name, provider string, info metadata.SeriesInfo) error {
	covers := s.memberCovers(ctx, info.Members)
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.GetSeriesMatch(ctx, key); err == nil {
			return nil // matched by a person meanwhile
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := q.EnsureDirectoryEntry(ctx, sqlcgen.EnsureDirectoryEntryParams{Kind: KindSeries, NameKey: key}); err != nil {
			return err
		}
		if _, err := q.LockDirectoryEntry(ctx, sqlcgen.LockDirectoryEntryParams{Kind: KindSeries, NameKey: key}); err != nil {
			return err
		}
		saved, err := q.ListDirectoryValues(ctx, sqlcgen.ListDirectoryValuesParams{Kind: KindSeries, NameKey: key})
		if err != nil {
			return err
		}
		has := map[string]bool{}
		for _, v := range saved {
			has[v.Field] = true
		}
		offered := map[string]any{}
		if info.Description != "" {
			offered["description"] = info.Description
		}
		if info.BookCount > 0 {
			offered["book_count"] = info.BookCount
		}
		if info.Status != "" {
			offered["status"] = info.Status
		}
		for field, v := range offered {
			if has[field] {
				continue
			}
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			if err := q.UpsertDirectoryValue(ctx, sqlcgen.UpsertDirectoryValueParams{Kind: KindSeries, NameKey: key, Field: field, Value: raw,
				Provider: &provider, ProviderUrl: &info.PageURL}); err != nil {
				return err
			}
		}
		if err := q.UpsertSeriesMatch(ctx, sqlcgen.UpsertSeriesMatchParams{NameKey: key, Provider: provider, ProviderRef: info.ID,
			ProviderName: info.Name, Url: info.PageURL}); err != nil {
			return err
		}
		if err := s.storeSeriesMembers(ctx, q, key, info.Members, covers, nil); err != nil {
			return err
		}
		if err := q.ScheduleSeriesCheck(ctx, sqlcgen.ScheduleSeriesCheckParams{NameKey: key, AfterSeconds: nextCheck(info, now).Seconds(),
			Completed: info.Status == "complete"}); err != nil {
			return err
		}
		return q.BumpDirectoryEntry(ctx, sqlcgen.BumpDirectoryEntryParams{Kind: KindSeries, NameKey: key})
	})
}

// MatchDueSeries looks up unmatched series in the background, within the daily budget and spaced apart. It returns how
// many were looked up.
func (s *Service) MatchDueSeries(ctx context.Context) (int, error) {
	if s.online == nil {
		return 0, nil
	}
	due, err := s.q.UnmatchedSeriesDue(ctx, SeriesMatchBatch)
	if err != nil {
		return 0, err
	}
	done := 0
	for _, d := range due {
		calls, err := s.q.TakeSeriesCheckBudgetN(ctx, seriesMatchCost)
		if err != nil {
			return done, err
		}
		if calls > SeriesCheckDailyBudget {
			return done, nil
		}
		if done > 0 {
			select {
			case <-ctx.Done():
				return done, ctx.Err()
			case <-time.After(s.online.spacing()):
			}
		}
		done++
		if err := s.autoMatchSeries(ctx, d.Name, d.NameKey); err != nil {
			return done, err
		}
	}
	return done, nil
}

// SeriesToConfirm lists the series an automatic lookup could not settle, for an administrator (ADR-0150).
func (s *Service) SeriesToConfirm(ctx context.Context, user uuid.UUID) (wire.SeriesToConfirmList, error) {
	out := wire.SeriesToConfirmList{Items: []wire.SeriesToConfirm{}}
	rows, err := s.q.SeriesToConfirm(ctx, user)
	if err != nil {
		return out, dbErr(err)
	}
	for _, r := range rows {
		var found []matchCandidate
		if err := json.Unmarshal(r.Candidates, &found); err != nil {
			return out, dbErr(err)
		}
		item := wire.SeriesToConfirm{Name: r.Name, Reason: r.Reason, CheckedAt: r.AttemptedAt.UTC(), Found: []wire.SeriesFound{}}
		for _, c := range found {
			item.Found = append(item.Found, wire.SeriesFound{Provider: c.Provider, Name: c.Name, Books: c.Books})
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// DismissSeriesMatch stops automatic lookups for a series until someone matches it by hand.
func (s *Service) DismissSeriesMatch(ctx context.Context, user uuid.UUID, name string) error {
	n, err := s.directoryName(ctx, user, KindSeries, name)
	if err != nil {
		return err
	}
	if err := s.q.RecordMatchAttempt(ctx, sqlcgen.RecordMatchAttemptParams{NameKey: n.NameKey, Name: n.Name, Outcome: attemptDismissed,
		Reason: "Dismissed by an administrator.", Candidates: []byte("[]"), RetryDays: 0}); err != nil {
		return dbErr(err)
	}
	return nil
}

// RunSeriesTick checks matched series that are due, looks up unmatched ones, asks for author releases, then sends
// release-day notices (ADR-0150). All share the daily budget; series checks go first, so known series stay current.
func (s *Service) RunSeriesTick(ctx context.Context) (int, error) {
	checked, err := s.CheckDueSeries(ctx)
	if err != nil {
		return checked, err
	}
	matched, err := s.MatchDueSeries(ctx)
	if err != nil {
		return checked + matched, err
	}
	asked, err := s.CheckAuthorReleases(ctx)
	if err != nil {
		return checked + matched + asked, err
	}
	sent, err := s.SendReleaseNotices(ctx)
	return checked + matched + asked + sent, err
}
