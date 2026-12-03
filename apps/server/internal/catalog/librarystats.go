package catalog

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// maxGenres is how many genres the chart lists (ADR-0125).
const maxGenres = 20

// pageBands are the page-count bands, smallest first. A count falls in the first band whose upper bound it is under.
var pageBands = []struct {
	label string
	below int
}{
	{"Under 100", 100}, {"100-199", 200}, {"200-299", 300}, {"300-399", 400}, {"400-499", 500},
	{"500-699", 700}, {"700-999", 1000}, {"1000 or more", int(^uint(0) >> 1)},
}

const libraryStatsTitlesSQL = `SELECT b.formats, b.published, b.page_count FROM title_rows($1) b
WHERE b.edition_count + b.recording_count + b.copy_count > 0`

// libraryStatsGenresSQL lists each visible title's genres: the title's own and those of the editions the caller can open.
const libraryStatsGenresSQL = `WITH visible AS (
  SELECT b.id FROM title_rows($1) b WHERE b.edition_count + b.recording_count + b.copy_count > 0
), vals AS (
  SELECT t.id AS title_id, effective_title_field(t.id, 'genres') AS v FROM visible t
  UNION ALL
  SELECT e.title_id, effective_edition_field(e.id, 'genres') FROM editions e
    JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = $1
    WHERE e.title_id IN (SELECT id FROM visible)
)
SELECT vals.title_id, btrim(x.name) FROM vals,
  jsonb_array_elements_text(CASE WHEN jsonb_typeof(vals.v) = 'array' THEN vals.v ELSE '[]'::jsonb END) AS x(name)
WHERE btrim(x.name) <> ''`

// publishedYear is the year at the start of a publication date such as "2019" or "2019-05-01", or 0.
func publishedYear(s string) int {
	s = strings.TrimSpace(s)
	if len(s) < 4 {
		return 0
	}
	y, err := strconv.Atoi(s[:4])
	if err != nil || y < 1 || (len(s) > 4 && s[4] >= '0' && s[4] <= '9') {
		return 0
	}
	return y
}

// LibraryStats counts the titles the caller can see by genre, format, publication decade and year, and page count
// (ADR-0125).
func (s *Service) LibraryStats(ctx context.Context, userID uuid.UUID) (wire.LibraryStats, error) {
	out := wire.LibraryStats{Genres: []wire.LibraryStatsBucket{}, Formats: []wire.LibraryStatsBucket{}, Decades: []wire.LibraryStatsBucket{},
		Years: []wire.LibraryStatsYear{}, PageCounts: []wire.LibraryStatsBucket{}}
	rows, err := s.pool.Query(ctx, libraryStatsTitlesSQL, userID)
	if err != nil {
		return wire.LibraryStats{}, unavailable(err)
	}
	formats := map[string]int64{}
	years := map[int]int64{}
	decades := map[int]int64{}
	bands := make([]int64, len(pageBands))
	for rows.Next() {
		var (
			f         []string
			published *string
			pages     *int32
		)
		if err := rows.Scan(&f, &published, &pages); err != nil {
			rows.Close()
			return wire.LibraryStats{}, unavailable(err)
		}
		out.Titles++
		for _, name := range f {
			formats[name]++
		}
		y := 0
		if published != nil {
			y = publishedYear(*published)
		}
		if y == 0 {
			out.WithoutPublished++
		} else {
			years[y]++
			decades[y/10*10]++
		}
		if pages == nil || *pages < 1 {
			out.WithoutPageCount++
			continue
		}
		for i, b := range pageBands {
			if int(*pages) < b.below {
				bands[i]++
				break
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return wire.LibraryStats{}, unavailable(err)
	}

	genreRows, err := s.pool.Query(ctx, libraryStatsGenresSQL, userID)
	if err != nil {
		return wire.LibraryStats{}, unavailable(err)
	}
	type genre struct {
		label  string
		titles map[uuid.UUID]bool
	}
	genres := map[string]*genre{}
	withGenre := map[uuid.UUID]bool{}
	for genreRows.Next() {
		var (
			id   uuid.UUID
			name string
		)
		if err := genreRows.Scan(&id, &name); err != nil {
			genreRows.Close()
			return wire.LibraryStats{}, unavailable(err)
		}
		key := strings.ToLower(name)
		g := genres[key]
		if g == nil {
			g = &genre{label: name, titles: map[uuid.UUID]bool{}}
			genres[key] = g
		}
		g.titles[id] = true
		withGenre[id] = true
	}
	genreRows.Close()
	if err := genreRows.Err(); err != nil {
		return wire.LibraryStats{}, unavailable(err)
	}
	out.WithoutGenre = out.Titles - int64(len(withGenre))
	out.GenreCount = int64(len(genres))
	for _, g := range genres {
		out.Genres = append(out.Genres, wire.LibraryStatsBucket{Label: g.label, Count: int64(len(g.titles))})
	}
	sortBuckets(out.Genres)
	if len(out.Genres) > maxGenres {
		out.Genres = out.Genres[:maxGenres]
	}
	for name, n := range formats {
		out.Formats = append(out.Formats, wire.LibraryStatsBucket{Label: name, Count: n})
	}
	sortBuckets(out.Formats)
	for d, n := range decades {
		out.Decades = append(out.Decades, wire.LibraryStatsBucket{Label: strconv.Itoa(d) + "s", Count: n})
	}
	sort.Slice(out.Decades, func(i, j int) bool { return out.Decades[i].Label < out.Decades[j].Label })
	for y, n := range years {
		out.Years = append(out.Years, wire.LibraryStatsYear{Year: int64(y), Count: n})
	}
	sort.Slice(out.Years, func(i, j int) bool { return out.Years[i].Year < out.Years[j].Year })
	for i, b := range pageBands {
		if bands[i] > 0 {
			out.PageCounts = append(out.PageCounts, wire.LibraryStatsBucket{Label: b.label, Count: bands[i]})
		}
	}
	return out, nil
}

// sortBuckets orders by count, largest first, then by label so equal counts keep a stable order.
func sortBuckets(b []wire.LibraryStatsBucket) {
	sort.Slice(b, func(i, j int) bool {
		if b[i].Count != b[j].Count {
			return b[i].Count > b[j].Count
		}
		return strings.ToLower(b[i].Label) < strings.ToLower(b[j].Label)
	})
}
