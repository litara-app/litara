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
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// TitleSeriesSuggestions offers what matched series lists know about a title and the library does not (ADR-0155): a
// series for a title filed under none, or another number for a title filed under a matched series. A field a person
// locked or cleared on purpose is never suggested, and nothing is stored.
func (s *Service) TitleSeriesSuggestions(ctx context.Context, user, titleID uuid.UUID) (wire.SeriesSuggestions, error) {
	out := wire.SeriesSuggestions{Items: []wire.SeriesSuggestion{}}
	t, err := s.q.SuggestionTitle(ctx, sqlcgen.SuggestionTitleParams{TitleID: titleID, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return out, apperr.ErrNotFound
	}
	if err != nil {
		return out, dbErr(err)
	}
	keys := []string{}
	for _, a := range t.Authors {
		if k := authorKey(a); k != "" && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return out, nil
	}
	members, err := s.q.MatchedMembersByAuthor(ctx, keys)
	if err != nil {
		return out, dbErr(err)
	}
	if t.SeriesName == nil || strings.TrimSpace(*t.SeriesName) == "" {
		if t.SeriesHeld {
			return out, nil
		}
		return s.seriesSuggestions(ctx, user, t, members, nil, "main", out)
	}
	key := strings.ToLower(*t.SeriesName)
	if !t.IndexHeld {
		var listed []sqlcgen.MatchedMembersByAuthorRow
		for _, m := range members {
			if m.NameKey == key {
				listed = append(listed, m)
			}
		}
		if p, ok := listedNumber(t.Title, listed, func(m sqlcgen.MatchedMembersByAuthorRow) (string, int32) { return m.Title, m.Position }); ok &&
			(t.SeriesIndex == nil || *t.SeriesIndex != float64(p)) {
			out.Items = append(out.Items, wire.SeriesSuggestion{TitleID: t.ID.String(), Title: t.Title, Kind: "number", AddAs: "main", Series: *t.SeriesName,
				Number: float64(p), CurrentNumber: t.SeriesIndex, Provider: listed[0].Provider, ProviderSeries: listed[0].ProviderName})
		}
	}
	// Other matched series that list the book are offered as further series (ADR-0163).
	also, err := s.q.ListTitleAlsoIn(ctx, t.ID)
	if err != nil {
		return out, dbErr(err)
	}
	skip := []string{key}
	for _, a := range also {
		skip = append(skip, strings.ToLower(a.SeriesName))
	}
	return s.seriesSuggestions(ctx, user, t, members, skip, "also_in", out)
}

// seriesSuggestions offers each matched series, other than those to skip, whose list names the title.
func (s *Service) seriesSuggestions(ctx context.Context, user uuid.UUID, t sqlcgen.SuggestionTitleRow, members []sqlcgen.MatchedMembersByAuthorRow,
	skip []string, addAs string, out wire.SeriesSuggestions) (wire.SeriesSuggestions, error) {
	seen := map[string]bool{}
	for _, k := range skip {
		seen[k] = true
	}
	for _, m := range members {
		if seen[m.NameKey] || !metadata.SameTitle(t.Title, m.Title) || !metadata.SharesAuthor(t.Authors, m.Authors) {
			continue
		}
		seen[m.NameKey] = true
		// The series must be one the person can see; it is offered under the spelling their library uses.
		n, err := s.directoryName(ctx, user, KindSeries, m.NameKey)
		if errors.Is(err, apperr.ErrNotFound) {
			continue
		}
		if err != nil {
			return out, err
		}
		var current *float64
		if addAs == "main" {
			current = t.SeriesIndex
		}
		out.Items = append(out.Items, wire.SeriesSuggestion{TitleID: t.ID.String(), Title: t.Title, Kind: "series", AddAs: addAs, Series: n.Name,
			Number: float64(m.Position), CurrentNumber: current, Provider: m.Provider, ProviderSeries: m.ProviderName})
	}
	return out, nil
}

// SeriesNumberSuggestions lists the titles of a matched series whose number differs from the one the matched list gives
// them (ADR-0155).
func (s *Service) SeriesNumberSuggestions(ctx context.Context, user uuid.UUID, name string) (wire.SeriesSuggestions, error) {
	out := wire.SeriesSuggestions{Items: []wire.SeriesSuggestion{}}
	n, err := s.directoryName(ctx, user, KindSeries, name)
	if err != nil {
		return out, err
	}
	match, err := s.q.GetSeriesMatch(ctx, n.NameKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, dbErr(err)
	}
	members, err := s.q.ListSeriesMembers(ctx, n.NameKey)
	if err != nil {
		return out, dbErr(err)
	}
	titles, err := s.q.SeriesTitlesForSuggestions(ctx, sqlcgen.SeriesTitlesForSuggestionsParams{NameKey: n.NameKey, UserID: user})
	if err != nil {
		return out, dbErr(err)
	}
	for _, t := range titles {
		if t.IndexHeld {
			continue
		}
		p, ok := listedNumber(t.Title, members, func(m sqlcgen.ListSeriesMembersRow) (string, int32) { return m.Title, m.Position })
		if !ok || (t.SeriesIndex != nil && *t.SeriesIndex == float64(p)) {
			continue
		}
		out.Items = append(out.Items, wire.SeriesSuggestion{TitleID: t.ID.String(), Title: t.Title, Kind: "number", AddAs: "main", Series: n.Name,
			Number: float64(p), CurrentNumber: t.SeriesIndex, Provider: match.Provider, ProviderSeries: match.ProviderName})
	}
	return out, nil
}

// listedNumber is the one position a list gives a title. A title the list names at two different positions gets none,
// since either could be wrong.
func listedNumber[M any](title string, members []M, of func(M) (string, int32)) (int32, bool) {
	var found int32
	for _, m := range members {
		mt, p := of(m)
		if !metadata.SameTitle(title, mt) {
			continue
		}
		if found != 0 && found != p {
			return 0, false
		}
		found = p
	}
	return found, found != 0
}
