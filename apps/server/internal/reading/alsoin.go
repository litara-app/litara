package reading

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// visibleTitle is a title the user can see, or not found.
func (s *Service) visibleTitle(ctx context.Context, user, titleID uuid.UUID) (sqlcgen.SuggestionTitleRow, error) {
	t, err := s.q.SuggestionTitle(ctx, sqlcgen.SuggestionTitleParams{TitleID: titleID, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return t, apperr.ErrNotFound
	}
	if err != nil {
		return t, dbErr(err)
	}
	return t, nil
}

// TitleAlsoIn lists the further series a title is filed under besides its main one (ADR-0163).
func (s *Service) TitleAlsoIn(ctx context.Context, user, titleID uuid.UUID) (wire.TitleAlsoIn, error) {
	out := wire.TitleAlsoIn{Items: []wire.AlsoInSeries{}}
	t, err := s.visibleTitle(ctx, user, titleID)
	if err != nil {
		return out, err
	}
	if t.SeriesName != nil && strings.TrimSpace(*t.SeriesName) != "" {
		out.Main = &wire.AlsoInSeries{Series: *t.SeriesName, Number: t.SeriesIndex}
	}
	rows, err := s.q.ListTitleAlsoIn(ctx, titleID)
	if err != nil {
		return out, dbErr(err)
	}
	for _, r := range rows {
		out.Items = append(out.Items, wire.AlsoInSeries{Series: r.SeriesName, Number: r.SeriesIndex})
	}
	return out, nil
}

// AddTitleAlsoIn files a title under a further series, or changes its number there. A series the library already
// names is stored under the library's spelling. The title's main series cannot also be a further one.
func (s *Service) AddTitleAlsoIn(ctx context.Context, user, titleID uuid.UUID, w wire.AlsoInSeries) (wire.TitleAlsoIn, error) {
	t, err := s.visibleTitle(ctx, user, titleID)
	if err != nil {
		return wire.TitleAlsoIn{}, err
	}
	name := strings.TrimSpace(w.Series)
	if name == "" {
		return wire.TitleAlsoIn{}, apperr.Validation("series must not be empty")
	}
	if t.SeriesName == nil || strings.TrimSpace(*t.SeriesName) == "" {
		return wire.TitleAlsoIn{}, apperr.Validation("This book has no main series yet: set its series instead.")
	}
	if strings.EqualFold(strings.TrimSpace(*t.SeriesName), name) {
		return wire.TitleAlsoIn{}, apperr.Validation("This is already the book's main series.")
	}
	if n, err := s.directoryName(ctx, user, KindSeries, name); err == nil {
		name = n.Name
	} else if !errors.Is(err, apperr.ErrNotFound) {
		return wire.TitleAlsoIn{}, err
	}
	if err := s.q.UpsertTitleAlsoIn(ctx, sqlcgen.UpsertTitleAlsoInParams{TitleID: titleID, SeriesName: name, SeriesIndex: w.Number,
		AddedBy: uuid.NullUUID{UUID: user, Valid: true}}); err != nil {
		return wire.TitleAlsoIn{}, dbErr(err)
	}
	return s.TitleAlsoIn(ctx, user, titleID)
}

// RemoveTitleAlsoIn takes a title out of a further series.
func (s *Service) RemoveTitleAlsoIn(ctx context.Context, user, titleID uuid.UUID, name string) (wire.TitleAlsoIn, error) {
	if _, err := s.visibleTitle(ctx, user, titleID); err != nil {
		return wire.TitleAlsoIn{}, err
	}
	n, err := s.q.DeleteTitleAlsoIn(ctx, sqlcgen.DeleteTitleAlsoInParams{TitleID: titleID, SeriesName: strings.TrimSpace(name)})
	if err != nil {
		return wire.TitleAlsoIn{}, dbErr(err)
	}
	if n == 0 {
		return wire.TitleAlsoIn{}, apperr.ErrNotFound
	}
	return s.TitleAlsoIn(ctx, user, titleID)
}

// SeriesAlsoIn lists the titles filed under a series as a further series, for its reading order.
func (s *Service) SeriesAlsoIn(ctx context.Context, user uuid.UUID, name string) (wire.SeriesAlsoIn, error) {
	out := wire.SeriesAlsoIn{Items: []wire.SeriesAlsoInBook{}}
	rows, err := s.q.SeriesAlsoIn(ctx, sqlcgen.SeriesAlsoInParams{NameKey: strings.ToLower(strings.TrimSpace(name)), UserID: user})
	if err != nil {
		return out, dbErr(err)
	}
	for _, r := range rows {
		out.Items = append(out.Items, wire.SeriesAlsoInBook{TitleID: r.ID.String(), Title: r.Title, Number: r.SeriesIndex, MainSeries: r.MainSeries})
	}
	return out, nil
}

// MatchedSeriesList is a matched series' whole list with what the viewer has, to preview it before filing a book
// under it (ADR-0163).
func (s *Service) MatchedSeriesList(ctx context.Context, user uuid.UUID, name string) (wire.MatchedSeriesList, error) {
	out := wire.MatchedSeriesList{Items: []wire.MatchedSeriesBook{}}
	n, err := s.directoryName(ctx, user, KindSeries, name)
	if err != nil {
		return out, err
	}
	out.Series = n.Name
	match, err := s.q.GetSeriesMatch(ctx, n.NameKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, dbErr(err)
	}
	out.Match = &wire.SeriesMatch{Provider: match.Provider, Name: match.ProviderName, URL: match.Url}
	members, err := s.q.ListSeriesMembers(ctx, n.NameKey)
	if err != nil {
		return out, dbErr(err)
	}
	keys := []string{}
	for _, m := range members {
		for _, a := range m.Authors {
			if k := authorKey(a); k != "" && !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	owned, err := s.q.OwnedForSeries(ctx, sqlcgen.OwnedForSeriesParams{UserID: user, NameKey: n.NameKey, AuthorKeys: keys})
	if err != nil {
		return out, dbErr(err)
	}
	for _, m := range members {
		held, _ := ownedMember(m, owned)
		out.Items = append(out.Items, wire.MatchedSeriesBook{Number: int(m.Position), Title: m.Title, Authors: append([]string{}, m.Authors...),
			Released: m.Released, Owned: held})
	}
	return out, nil
}
