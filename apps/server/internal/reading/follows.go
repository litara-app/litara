package reading

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/authorname"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Follows, author releases and release-day notices (ADR-0150 points 7 and 8).
const (
	// Authors someone follows are asked about weekly; the rest of the libraries' authors, for the "every author"
	// switch, monthly.
	releaseCheckFollowed = 7 * 24 * time.Hour
	releaseCheckOthers   = 30 * 24 * time.Hour
	// releaseBatches is how many author release requests one tick makes, each about metadata.MaxReleaseAuthors authors.
	releaseBatches = 4
	// maxComingSoon caps the Coming soon list.
	maxComingSoon = 2000
)

const (
	followStarted = "started"
	followChosen  = "chosen"
)

// followSet is what a reader follows: authors by author_key and by name key (authorname.Key), series by lowercased name.
type followSet struct {
	authors     map[string]bool
	authorNames map[string]bool
	series      map[string]bool
	items       []wire.Follow
}

func (f followSet) count() int { return len(f.authors) + len(f.series) }

// follows works out what a reader follows: the authors and series of books they started or finished, less those they
// unfollowed, and those they followed by hand.
func (s *Service) follows(ctx context.Context, user uuid.UUID) (followSet, error) {
	out := followSet{authors: map[string]bool{}, authorNames: map[string]bool{}, series: map[string]bool{}, items: []wire.Follow{}}
	started, err := s.q.StartedNames(ctx, user)
	if err != nil {
		return out, err
	}
	choices, err := s.q.ListFollowChoices(ctx, user)
	if err != nil {
		return out, err
	}
	id := func(kind, key string) string { return kind + "\x00" + key }
	chosen := map[string]bool{}
	for _, c := range choices {
		chosen[id(c.Kind, c.NameKey)] = c.Following
	}
	add := func(kind, key, name string, following bool, source string) {
		out.items = append(out.items, wire.Follow{Kind: kind, Name: name, Following: following, Source: source})
		if !following {
			return
		}
		if kind == KindAuthor {
			out.authors[key] = true
			out.authorNames[authorname.Key(name)] = true
		} else {
			out.series[key] = true
		}
	}
	seen := map[string]bool{}
	for _, st := range started {
		seen[id(st.Kind, st.NameKey)] = true
		following, set := chosen[id(st.Kind, st.NameKey)]
		add(st.Kind, st.NameKey, st.Name, !set || following, followStarted)
	}
	for _, c := range choices {
		if !seen[id(c.Kind, c.NameKey)] && c.Following {
			add(c.Kind, c.NameKey, c.Name, true, followChosen)
		}
	}
	sort.SliceStable(out.items, func(i, j int) bool {
		a, b := out.items[i], out.items[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out, nil
}

// Follows lists the authors and series the reader follows, and the started ones they unfollowed.
func (s *Service) Follows(ctx context.Context, user uuid.UUID) (wire.FollowList, error) {
	f, err := s.follows(ctx, user)
	if err != nil {
		return wire.FollowList{}, dbErr(err)
	}
	return wire.FollowList{Items: f.items}, nil
}

// SetFollow follows or unfollows an author or series the reader can see. The choice is kept even for one followed
// because a book of it was started, so unfollowing it lasts.
func (s *Service) SetFollow(ctx context.Context, user uuid.UUID, w wire.FollowChange) (wire.FollowList, error) {
	if w.Kind != KindAuthor && w.Kind != KindSeries {
		return wire.FollowList{}, apperr.Validation("Follow an author or a series.")
	}
	n, err := s.directoryName(ctx, user, w.Kind, w.Name)
	if err != nil {
		return wire.FollowList{}, err
	}
	if err := s.q.SetFollow(ctx, sqlcgen.SetFollowParams{UserID: user, Kind: w.Kind, NameKey: n.NameKey, Name: n.Name, Following: w.Follow}); err != nil {
		return wire.FollowList{}, dbErr(err)
	}
	return s.Follows(ctx, user)
}

// ComingSoon lists books out within the last 60 days, or announced, that the viewer lacks: from matched series and
// from authors' release lists, for what they follow or, with ScopeAll, for every author and series they can see.
func (s *Service) ComingSoon(ctx context.Context, user uuid.UUID, scope string) (wire.ComingSoon, error) {
	if scope != wire.ScopeAll {
		scope = wire.ScopeFollowed
	}
	out := wire.ComingSoon{Scope: scope, Items: []wire.ReleaseItem{}}
	f, err := s.follows(ctx, user)
	if err != nil {
		return out, dbErr(err)
	}
	out.Following = f.count()
	now := s.now()
	since := now.Add(-newFor).Format("2006-01-02")

	// Series books first: they carry the library's own series name and number.
	members, err := s.q.VisibleSeriesMembers(ctx, user)
	if err != nil {
		return out, dbErr(err)
	}
	followsMember := func(m sqlcgen.VisibleSeriesMembersRow) bool {
		if f.series[m.NameKey] {
			return true
		}
		for _, a := range m.Authors {
			if f.authorNames[authorname.Key(a)] {
				return true
			}
		}
		return false
	}
	var keys, authorKeys []string
	seenKey, seenAuthor := map[string]bool{}, map[string]bool{}
	addAuthors := func(names []string) {
		for _, a := range names {
			if k := authorKey(a); k != "" && !seenAuthor[k] {
				seenAuthor[k] = true
				authorKeys = append(authorKeys, k)
			}
		}
	}
	var picked []sqlcgen.VisibleSeriesMembersRow
	lastOut := map[string]int32{}
	for _, m := range members {
		if m.Released != "" && released(m.Released, now) {
			lastOut[m.NameKey] = max(lastOut[m.NameKey], m.Position)
		}
		if scope == wire.ScopeFollowed && !followsMember(m) {
			continue
		}
		picked = append(picked, m)
		if !seenKey[m.NameKey] {
			seenKey[m.NameKey] = true
			keys = append(keys, m.NameKey)
		}
		addAuthors(m.Authors)
	}

	// Author releases of every author the viewer can see; followed ones are those of a followed author or series.
	releaseKeys, err := s.q.VisibleAuthorKeys(ctx, user)
	if err != nil {
		return out, dbErr(err)
	}
	followsRelease := func(r sqlcgen.AuthorReleasesForRow) bool {
		return f.authors[r.AuthorKey] || (r.SeriesName != "" && f.series[strings.ToLower(r.SeriesName)])
	}
	var releases []sqlcgen.AuthorReleasesForRow
	if len(releaseKeys) > 0 {
		all, err := s.q.AuthorReleasesFor(ctx, sqlcgen.AuthorReleasesForParams{AuthorKeys: releaseKeys, Since: since})
		if err != nil {
			return out, dbErr(err)
		}
		for _, r := range all {
			if scope == wire.ScopeAll || followsRelease(r) {
				releases = append(releases, r)
			}
		}
	}
	for _, r := range releases {
		addAuthors(r.Authors)
	}

	var owned []sqlcgen.OwnedForAllSeriesRow
	if len(keys) > 0 || len(authorKeys) > 0 {
		if owned, err = s.q.OwnedForAllSeries(ctx, sqlcgen.OwnedForAllSeriesParams{UserID: user, NameKeys: append([]string{}, keys...), AuthorKeys: append([]string{}, authorKeys...)}); err != nil {
			return out, dbErr(err)
		}
	}
	holds := func(title string, authors []string) bool {
		for _, o := range owned {
			if metadata.SameTitle(o.Title, title) && metadata.SharesAuthor(o.Authors, authors) {
				return true
			}
		}
		return false
	}

	for _, m := range picked {
		list := make([]sqlcgen.OwnedForSeriesRow, 0, len(owned))
		for _, o := range owned {
			list = append(list, sqlcgen.OwnedForSeriesRow{Title: o.Title, Authors: o.Authors, SeriesIndex: o.SeriesIndex, InSeries: o.SeriesKey == m.NameKey})
		}
		if held, _ := ownedMember(sqlcgen.ListSeriesMembersRow{Position: m.Position, Title: m.Title, Authors: m.Authors, Released: m.Released}, list); held {
			continue
		}
		state := memberState(m.Released, m.Position, lastOut[m.NameKey], now)
		if state == wire.MemberMissing {
			continue
		}
		item := wire.ReleaseItem{Key: "series:" + m.NameKey + ":" + strconv.Itoa(int(m.Position)), Title: m.Title, Authors: nonNil(m.Authors),
			Released: m.Released, State: state, URL: m.Url, SeriesName: m.SeriesName, SeriesNumber: int(m.Position), Followed: followsMember(m)}
		if m.CoverVersion.Valid {
			item.CoverPath = "/series/missing/cover?" + url.Values{"name": {m.SeriesName}, "number": {strconv.Itoa(int(m.Position))},
				"v": {m.CoverVersion.UUID.String()}}.Encode()
		}
		out.Items = append(out.Items, item)
	}

	seenBook := map[string]bool{}
	for _, r := range releases {
		key := r.Provider + ":" + r.BookID
		if seenBook[key] {
			continue
		}
		seenBook[key] = true
		if holds(r.Title, r.Authors) || listed(out.Items, r.Title, r.Authors) {
			continue
		}
		state := wire.MemberComing
		if released(r.Released, now) {
			state = wire.MemberNew
		}
		item := wire.ReleaseItem{Key: key, Title: r.Title, Authors: nonNil(r.Authors), Released: r.Released, State: state, URL: r.Url,
			SeriesName: r.SeriesName, SeriesNumber: int(r.SeriesPosition), Followed: followsRelease(r)}
		if r.CoverVersion.Valid {
			item.CoverPath = "/releases/cover?" + url.Values{"provider": {r.Provider}, "id": {r.BookID}, "v": {r.CoverVersion.UUID.String()}}.Encode()
		}
		out.Items = append(out.Items, item)
	}

	// Soonest first, undated last; a year alone sorts before that year's dated books.
	sort.SliceStable(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if (a.Released == "") != (b.Released == "") {
			return b.Released == ""
		}
		if a.Released != b.Released {
			return a.Released < b.Released
		}
		return strings.ToLower(a.Title) < strings.ToLower(b.Title)
	})
	if len(out.Items) > maxComingSoon {
		out.Items = out.Items[:maxComingSoon]
	}
	return out, nil
}

// listed reports whether a book of this title and author is already in the list.
func listed(items []wire.ReleaseItem, title string, authors []string) bool {
	for _, it := range items {
		if metadata.SameTitle(it.Title, title) && metadata.SharesAuthor(it.Authors, authors) {
			return true
		}
	}
	return false
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ReleaseCover is the stored cover of an author release, for a viewer who can see a title of that author.
func (s *Service) ReleaseCover(ctx context.Context, user uuid.UUID, provider, id string) ([]byte, uuid.UUID, error) {
	row, err := s.q.GetAuthorReleaseCover(ctx, sqlcgen.GetAuthorReleaseCoverParams{Provider: provider, BookID: id, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, uuid.Nil, apperr.ErrNotFound
	}
	if err != nil {
		return nil, uuid.Nil, dbErr(err)
	}
	return row.Cover, row.CoverVersion.UUID, nil
}

// followedAuthorsAnywhere gathers the authors any active reader follows, so their releases are asked for first.
func (s *Service) followedAuthorsAnywhere(ctx context.Context) (map[string]bool, error) {
	users, err := s.q.ActiveUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, u := range users {
		f, err := s.follows(ctx, u)
		if err != nil {
			return nil, err
		}
		for k := range f.authors {
			out[k] = true
		}
	}
	return out, nil
}

// releaseProvider is the provider author releases come from: Hardcover, when it is set up and enabled.
func (s *Service) releaseProvider(ctx context.Context) (metadata.ReleaseProvider, error) {
	if s.online == nil {
		return nil, nil
	}
	p, ok := s.online.Providers[metadata.ProviderHardcover].(metadata.ReleaseProvider)
	if !ok || !metadata.Configured(p) {
		return nil, nil
	}
	enabled, err := s.q.ReleaseProviderEnabled(ctx, p.Name())
	if err != nil || !enabled {
		return nil, err
	}
	return p, nil
}

// CheckAuthorReleases asks for the recent and coming books of authors whose turn has come, several authors a request,
// followed authors first, within the shared daily budget and spaced apart. It returns how many requests were made.
func (s *Service) CheckAuthorReleases(ctx context.Context) (int, error) {
	p, err := s.releaseProvider(ctx)
	if err != nil || p == nil {
		return 0, err
	}
	if err := s.q.SyncAuthorReleaseChecks(ctx); err != nil {
		return 0, err
	}
	due, err := s.q.DueAuthorReleaseChecks(ctx, int32(metadata.MaxReleaseAuthors*releaseBatches))
	if err != nil || len(due) == 0 {
		return 0, err
	}
	followed, err := s.followedAuthorsAnywhere(ctx)
	if err != nil {
		return 0, err
	}
	sort.SliceStable(due, func(i, j int) bool { return followed[due[i].AuthorKey] && !followed[due[j].AuthorKey] })
	since := s.now().Add(-newFor).Format("2006-01-02")
	calls := 0
	for start := 0; start < len(due); start += metadata.MaxReleaseAuthors {
		batch := due[start:min(start+metadata.MaxReleaseAuthors, len(due))]
		used, err := s.q.TakeSeriesCheckBudget(ctx)
		if err != nil {
			return calls, err
		}
		if used > SeriesCheckDailyBudget {
			return calls, nil
		}
		if calls > 0 {
			select {
			case <-ctx.Done():
				return calls, ctx.Err()
			case <-time.After(s.online.spacing()):
			}
		}
		calls++
		names := make([]string, len(batch))
		for i, a := range batch {
			names[i] = authorname.Form(a.Name)
		}
		releases, err := p.AuthorReleases(ctx, names, since)
		if err != nil {
			if ctx.Err() != nil {
				return calls, ctx.Err()
			}
			for _, a := range batch {
				if derr := s.q.DeferAuthorReleaseCheck(ctx, a.AuthorKey); derr != nil {
					return calls, fmt.Errorf("defer release check after %v: %w", err, derr)
				}
			}
			continue
		}
		for _, a := range batch {
			after := releaseCheckOthers
			if followed[a.AuthorKey] {
				after = releaseCheckFollowed
			}
			if err := s.storeAuthorReleases(ctx, a.AuthorKey, a.Name, releases, after); err != nil {
				return calls, err
			}
		}
	}
	return calls, nil
}

// storeAuthorReleases replaces an author's stored releases with those of the reply that name them, keeping covers
// whose address is unchanged.
func (s *Service) storeAuthorReleases(ctx context.Context, key, name string, all []metadata.Release, after time.Duration) error {
	want := authorname.Key(name)
	var mine []metadata.Release
	for _, r := range all {
		for _, a := range r.Authors {
			if authorname.Key(a) == want {
				mine = append(mine, r)
				break
			}
		}
	}
	old, err := s.q.ListAuthorReleaseCovers(ctx, key)
	if err != nil {
		return err
	}
	kept := map[string]sqlcgen.ListAuthorReleaseCoversRow{}
	for _, c := range old {
		kept[c.Provider+":"+c.BookID] = c
	}
	var fetch []metadata.SeriesMember
	var at []int
	for i, r := range mine {
		if c, ok := kept[r.Provider+":"+r.ID]; ok && c.CoverUrl == r.CoverURL {
			continue
		}
		fetch = append(fetch, metadata.SeriesMember{CoverURL: r.CoverURL})
		at = append(at, i)
	}
	covers := make([][]byte, len(mine))
	for j, img := range s.memberCovers(ctx, fetch) {
		covers[at[j]] = img
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteAuthorReleases(ctx, key); err != nil {
			return err
		}
		for i, r := range mine {
			p := sqlcgen.InsertAuthorReleaseParams{AuthorKey: key, Provider: r.Provider, BookID: r.ID, Title: r.Title, Authors: nonNil(r.Authors),
				Released: r.Released, Url: r.PageURL, SeriesName: r.SeriesName, SeriesPosition: int32(r.SeriesPosition), CoverUrl: r.CoverURL, Cover: covers[i]}
			if c, ok := kept[r.Provider+":"+r.ID]; ok && covers[i] == nil && c.CoverUrl == r.CoverURL {
				p.Cover, p.CoverVersion = c.Cover, c.CoverVersion
			}
			if p.Cover == nil {
				p.CoverUrl = ""
			}
			if err := q.InsertAuthorRelease(ctx, p); err != nil {
				return err
			}
		}
		return q.ScheduleAuthorReleaseCheck(ctx, sqlcgen.ScheduleAuthorReleaseCheckParams{AuthorKey: key, AfterSeconds: after.Seconds()})
	})
}

// SendReleaseNotices adds one notice per reader and book on its release day, for books of what they follow (ADR-0150
// point 8). It returns how many were sent.
func (s *Service) SendReleaseNotices(ctx context.Context) (int, error) {
	if s.online == nil || s.online.Notify == nil {
		return 0, nil
	}
	if err := s.q.PruneReleaseNotices(ctx); err != nil {
		return 0, err
	}
	users, err := s.q.ActiveUsers(ctx)
	if err != nil {
		return 0, err
	}
	today := s.now().Format("2006-01-02")
	sent := 0
	for _, u := range users {
		list, err := s.ComingSoon(ctx, u, wire.ScopeFollowed)
		if err != nil {
			return sent, err
		}
		for _, it := range list.Items {
			if it.Released != today {
				continue
			}
			n, err := s.q.MarkReleaseNotice(ctx, sqlcgen.MarkReleaseNoticeParams{UserID: u, BookKey: it.Key})
			if err != nil {
				return sent, err
			}
			if n == 0 {
				continue
			}
			if err := s.online.Notify(ctx, u, "Out today: "+it.Title, releaseDetail(it)); err != nil {
				return sent, err
			}
			sent++
		}
	}
	return sent, nil
}

// releaseDetail is a notice's second line: the series place and the authors.
func releaseDetail(it wire.ReleaseItem) string {
	var parts []string
	if it.SeriesName != "" && it.SeriesNumber > 0 {
		parts = append(parts, fmt.Sprintf("Book %d of %s", it.SeriesNumber, it.SeriesName))
	}
	if len(it.Authors) > 0 {
		parts = append(parts, strings.Join(it.Authors, ", "))
	}
	return strings.Join(parts, " · ")
}
