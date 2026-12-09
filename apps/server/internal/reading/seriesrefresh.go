package reading

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Scheduled series checks (ADR-0150). A matched series' book list is asked for again on a schedule, so books released
// or announced after the match appear without an administrator.
const (
	checkOngoing   = 7 * 24 * time.Hour
	checkDueSoon   = 2 * 24 * time.Hour
	checkCompleted = 90 * 24 * time.Hour
	// dueSoonWindow: a series with a book coming out within this long is checked more often.
	dueSoonWindow = 30 * 24 * time.Hour
	// newFor is how long a released book counts as new.
	newFor = 60 * 24 * time.Hour

	// SeriesCheckDailyBudget caps background provider calls a day, leaving the rest of a provider's limit to people.
	SeriesCheckDailyBudget = 500
	// SeriesCheckBatch is how many due series one tick checks.
	SeriesCheckBatch = 20
	// SeriesCheckSpacing is the least time between two background provider calls.
	SeriesCheckSpacing = 2 * time.Second
)

// errProviderCall marks a failure of the provider rather than of Litara's own storage.
var errProviderCall = errors.New("series provider call failed")

// nextCheck is how long until a series is checked again: rarely once complete, often while a book is due soon.
func nextCheck(info metadata.SeriesInfo, now time.Time) time.Duration {
	if info.Status == "complete" {
		return checkCompleted
	}
	soon := now.Add(dueSoonWindow)
	for _, m := range info.Members {
		if d, ok := releaseDay(m.Released); ok && d.After(now) && !d.After(soon) {
			return checkDueSoon
		}
	}
	return checkOngoing
}

// releaseDay is the day a book comes out, when the provider gives the full date.
func releaseDay(date string) (time.Time, bool) {
	if len(date) != 10 {
		return time.Time{}, false
	}
	d, err := time.Parse("2006-01-02", date)
	return d, err == nil
}

// memberState says whether a book the viewer lacks is out, newly out, or still to come. An undated book placed after
// every dated book that is out is taken to be still to come; one placed among them is taken to be out.
func memberState(date string, position int32, lastOut int32, now time.Time) string {
	if date == "" {
		if position > lastOut {
			return wire.MemberComing
		}
		return wire.MemberMissing
	}
	if !released(date, now) {
		return wire.MemberComing
	}
	if d, ok := releaseDay(date); ok && now.Sub(d) < newFor {
		return wire.MemberNew
	}
	return wire.MemberMissing
}

// storeSeriesMembers replaces a series' stored books with the provider's list, keeping each stored cover whose address
// has not changed and downloading the rest.
func (s *Service) storeSeriesMembers(ctx context.Context, q *sqlcgen.Queries, key string, members []metadata.SeriesMember, covers [][]byte, kept map[int32]sqlcgen.ListSeriesMemberCoversRow) error {
	if err := q.DeleteSeriesMembers(ctx, key); err != nil {
		return err
	}
	for i, m := range members {
		p := sqlcgen.InsertSeriesMemberParams{NameKey: key, Position: int32(m.Position), Title: m.Title, Authors: append([]string{}, m.Authors...),
			Released: m.Released, Url: m.PageURL, CoverUrl: m.CoverURL, Cover: covers[i]}
		if old, ok := kept[p.Position]; ok && covers[i] == nil {
			p.Cover, p.CoverVersion = old.Cover, old.CoverVersion
		}
		if p.Cover == nil {
			p.CoverUrl = ""
		}
		if err := q.InsertSeriesMember(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// refreshSeries asks the matched provider for a series' list again and stores it. It reports provider failures as
// errors so the caller can defer the next try.
func (s *Service) refreshSeries(ctx context.Context, key string, p metadata.PeopleProvider, ref string) error {
	info, err := p.Series(ctx, ref)
	if err != nil {
		return fmt.Errorf("%w: %w", errProviderCall, err)
	}
	old, err := s.q.ListSeriesMemberCovers(ctx, key)
	if err != nil {
		return err
	}
	kept := map[int32]sqlcgen.ListSeriesMemberCoversRow{}
	for _, c := range old {
		kept[c.Position] = c
	}
	// Download only covers that are new or whose address changed.
	var fetch []metadata.SeriesMember
	var at []int
	for i, m := range info.Members {
		if c, ok := kept[int32(m.Position)]; ok && m.CoverURL != "" && c.CoverUrl == m.CoverURL {
			continue
		}
		if c, ok := kept[int32(m.Position)]; ok && m.CoverURL == "" && c.CoverUrl == "" {
			continue
		}
		fetch = append(fetch, m)
		at = append(at, i)
	}
	covers := make([][]byte, len(info.Members))
	for j, img := range s.memberCovers(ctx, fetch) {
		covers[at[j]] = img
	}
	// A cover that failed to download keeps the stored one only if the address is unchanged; otherwise it is dropped.
	for i, m := range info.Members {
		if c, ok := kept[int32(m.Position)]; ok && covers[i] == nil && c.CoverUrl != m.CoverURL {
			delete(kept, int32(m.Position))
		}
	}
	now := s.now()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.GetSeriesMatch(ctx, key); err != nil {
			return err // removed meanwhile: pgx.ErrNoRows
		}
		if err := s.storeSeriesMembers(ctx, q, key, info.Members, covers, kept); err != nil {
			return err
		}
		return q.ScheduleSeriesCheck(ctx, sqlcgen.ScheduleSeriesCheckParams{NameKey: key, AfterSeconds: nextCheck(info, now).Seconds(),
			Completed: info.Status == "complete"})
	})
}

// CheckSeriesNow asks the matched provider for a series' books at once (ADR-0150: "Check for new books"), then
// returns what the viewer lacks.
func (s *Service) CheckSeriesNow(ctx context.Context, user uuid.UUID, name string) (wire.MissingBooks, error) {
	var none wire.MissingBooks
	n, err := s.directoryName(ctx, user, KindSeries, name)
	if err != nil {
		return none, err
	}
	match, err := s.q.GetSeriesMatch(ctx, n.NameKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, apperr.New(http.StatusConflict, "series_not_matched", "This series is not matched with an online record yet.")
	}
	if err != nil {
		return none, dbErr(err)
	}
	p, err := s.peopleProvider(ctx, user, KindSeries, n, match.Provider)
	if err != nil {
		return none, err
	}
	if err := s.refreshSeries(ctx, n.NameKey, p, match.ProviderRef); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s.MissingBooks(ctx, user, name)
		}
		if errors.Is(err, errProviderCall) {
			return none, providerError(err)
		}
		return none, dbErr(err)
	}
	return s.MissingBooks(ctx, user, name)
}

// CheckDueSeries checks matched series whose turn has come, within the daily budget and spaced apart. It returns how
// many were checked. A series whose provider is no longer set up or enabled is put off, not dropped.
func (s *Service) CheckDueSeries(ctx context.Context) (int, error) {
	if s.online == nil {
		return 0, nil
	}
	if err := s.q.PruneSeriesCheckBudget(ctx); err != nil {
		return 0, err
	}
	due, err := s.q.DueSeriesChecks(ctx, SeriesCheckBatch)
	if err != nil {
		return 0, err
	}
	checked := 0
	for _, d := range due {
		p := s.online.Providers[d.Provider]
		enabled, err := s.q.SeriesProviderEnabled(ctx, sqlcgen.SeriesProviderEnabledParams{NameKey: d.NameKey, Provider: d.Provider})
		if err != nil {
			return checked, err
		}
		if !enabled || !metadata.Configured(p) {
			if err := s.q.DeferSeriesCheck(ctx, d.NameKey); err != nil {
				return checked, err
			}
			continue
		}
		calls, err := s.q.TakeSeriesCheckBudget(ctx)
		if err != nil {
			return checked, err
		}
		if calls > SeriesCheckDailyBudget {
			return checked, nil
		}
		if checked > 0 {
			select {
			case <-ctx.Done():
				return checked, ctx.Err()
			case <-time.After(s.online.spacing()):
			}
		}
		checked++
		if err := s.refreshSeries(ctx, d.NameKey, p, d.ProviderRef); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if ctx.Err() != nil {
				return checked, ctx.Err()
			}
			if derr := s.q.DeferSeriesCheck(ctx, d.NameKey); derr != nil {
				return checked, fmt.Errorf("defer series check after %v: %w", err, derr)
			}
		}
	}
	return checked, nil
}

// SeriesCompletion counts, for every matched series the user can see, the books they lack by state, as MissingBooks
// would list them (ADR-0150). The key is the series' lowercased name.
func (s *Service) SeriesCompletion(ctx context.Context, user uuid.UUID) (map[string]wire.SeriesCompletion, error) {
	members, err := s.q.VisibleSeriesMembers(ctx, user)
	if err != nil {
		return nil, dbErr(err)
	}
	out := map[string]wire.SeriesCompletion{}
	if len(members) == 0 {
		return out, nil
	}
	bySeries := map[string][]sqlcgen.ListSeriesMembersRow{}
	keys, authorKeys := []string{}, []string{}
	seenAuthor := map[string]bool{}
	for _, m := range members {
		if _, ok := bySeries[m.NameKey]; !ok {
			keys = append(keys, m.NameKey)
		}
		bySeries[m.NameKey] = append(bySeries[m.NameKey], sqlcgen.ListSeriesMembersRow{Position: m.Position, Title: m.Title, Authors: m.Authors, Released: m.Released})
		for _, a := range m.Authors {
			if k := authorKey(a); k != "" && !seenAuthor[k] {
				seenAuthor[k] = true
				authorKeys = append(authorKeys, k)
			}
		}
	}
	titles, err := s.q.OwnedForAllSeries(ctx, sqlcgen.OwnedForAllSeriesParams{UserID: user, NameKeys: keys, AuthorKeys: authorKeys})
	if err != nil {
		return nil, dbErr(err)
	}
	now := s.now()
	for key, list := range bySeries {
		owned := make([]sqlcgen.OwnedForSeriesRow, 0, len(titles))
		for _, t := range titles {
			owned = append(owned, sqlcgen.OwnedForSeriesRow{Title: t.Title, Authors: t.Authors, SeriesIndex: t.SeriesIndex, InSeries: t.SeriesKey == key})
		}
		var lastOut int32
		for _, m := range list {
			if m.Released != "" && released(m.Released, now) {
				lastOut = max(lastOut, m.Position)
			}
		}
		var c wire.SeriesCompletion
		for _, m := range list {
			if held, _ := ownedMember(m, owned); held {
				continue
			}
			switch memberState(m.Released, m.Position, lastOut, now) {
			case wire.MemberNew:
				c.New++
				c.Missing++
			case wire.MemberComing:
				c.Coming++
				if m.Released != "" && (c.NextRelease == "" || m.Released < c.NextRelease) {
					c.NextRelease = m.Released
				}
			default:
				c.Missing++
			}
		}
		out[key] = c
	}
	return out, nil
}

func (o *Online) spacing() time.Duration {
	if o.Spacing > 0 {
		return o.Spacing
	}
	return SeriesCheckSpacing
}
