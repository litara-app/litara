package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// Authors lists the authors of the titles the user can see, by name ignoring case (ADR-0100).
// Order "first" sorts and files them by the name as written; otherwise by last name (ADR-0101). letter, when set,
// keeps only the authors filed under it.
func (s *Service) Authors(ctx context.Context, userID uuid.UUID, q, order, letter string, page, size int) (wire.DirectoryAuthors, error) {
	q = strings.TrimSpace(q)
	rows, err := s.q.ListAuthors(ctx, sqlcgen.ListAuthorsParams{UserID: userID, Q: q, Sort: order, Letter: letter,
		PageSize: int32(size), PageOffset: int32(page * size)})
	if err != nil {
		return wire.DirectoryAuthors{}, unavailable(err)
	}
	letters, err := s.q.CountAuthorLetters(ctx, sqlcgen.CountAuthorLettersParams{UserID: userID, Q: q, Sort: order})
	if err != nil {
		return wire.DirectoryAuthors{}, unavailable(err)
	}
	out := wire.DirectoryAuthors{Items: []wire.DirectoryAuthor{}, Letters: []string{}, Page: int64(page), Size: int64(size)}
	// Counts come in letter order with names outside A to Z first, the order the names sort in, so each letter's
	// first author follows all the authors counted before it.
	for _, l := range letters {
		if l.Letter != "" {
			out.Letters = append(out.Letters, l.Letter)
		}
		if letter == "" {
			name := l.Letter
			if name == "" {
				name = "#"
			}
			out.Starts = append(out.Starts, wire.LetterStart{Letter: name, Offset: out.Total})
		}
		if letter == "" || letter == l.Letter {
			out.Total += l.Authors
		}
	}
	for _, r := range rows {
		item := wire.DirectoryAuthor{Name: r.Name, Titles: r.Titles, CoverTitleID: r.CoverTitleID.String(), SeriesCount: r.SeriesCount,
			LastName: r.LastName, Covers: []wire.DirectoryCover{}}
		if err := json.Unmarshal(r.Covers, &item.Covers); err != nil {
			return wire.DirectoryAuthors{}, unavailable(err)
		}
		if r.PhotoVersion.Valid {
			v := r.PhotoVersion.UUID.String()
			item.PhotoVersion = &v
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// SeriesQuery chooses which series the directory lists and in what order (ADR-0100, ADR-0150).
type SeriesQuery struct {
	Q string
	// Show: all (default), missing, new, coming, unfinished, finished or unmatched.
	Show string
	// Sort: name (default), titles, missing, next, progress or added.
	Sort       string
	Page, Size int
	// Completion is each matched series' missing books by state, keyed by the lowercased name. Nil counts none.
	Completion map[string]wire.SeriesCompletion
}

// Series lists the series of the titles the user can see. It filters, sorts and pages in memory, because the
// completion counts come from matching provider lists against the user's titles (ADR-0150).
func (s *Service) Series(ctx context.Context, userID uuid.UUID, in SeriesQuery) (wire.DirectorySeriesPage, error) {
	rows, err := s.q.ListSeries(ctx, sqlcgen.ListSeriesParams{UserID: userID, Q: strings.TrimSpace(in.Q)})
	if err != nil {
		return wire.DirectorySeriesPage{}, unavailable(err)
	}
	type entry struct {
		item  wire.DirectorySeries
		key   string
		added time.Time
	}
	all := make([]entry, 0, len(rows))
	for _, r := range rows {
		c := in.Completion[r.NameKey]
		keep := true
		switch in.Show {
		case "missing":
			keep = c.Missing > 0
		case "new":
			keep = c.New > 0
		case "coming":
			keep = c.Coming > 0
		case "unfinished":
			keep = r.Finished < r.Titles
		case "finished":
			keep = r.Finished >= r.Titles
		case "unmatched":
			keep = !r.Matched
		}
		if keep {
			all = append(all, entry{key: r.NameKey, added: r.AddedAt, item: wire.DirectorySeries{Name: r.Name, Titles: r.Titles,
				CoverTitleID: r.CoverTitleID.String(), Authors: r.Authors, Finished: r.Finished, SeriesCompletion: c, Matched: r.Matched}})
		}
	}
	progress := func(i wire.DirectorySeries) float64 { return float64(i.Finished) / float64(max(i.Titles, 1)) }
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i].item, all[j].item
		switch in.Sort {
		case "titles":
			if a.Titles != b.Titles {
				return a.Titles > b.Titles
			}
		case "missing":
			if a.Missing != b.Missing {
				return a.Missing > b.Missing
			}
		case "next":
			if (a.NextRelease == "") != (b.NextRelease == "") {
				return b.NextRelease == ""
			}
			if a.NextRelease != b.NextRelease {
				return a.NextRelease < b.NextRelease
			}
		case "progress":
			if pa, pb := progress(a), progress(b); pa != pb {
				return pa > pb
			}
		case "added":
			if !all[i].added.Equal(all[j].added) {
				return all[i].added.After(all[j].added)
			}
		}
		return all[i].key < all[j].key
	})
	out := wire.DirectorySeriesPage{Items: []wire.DirectorySeries{}, Total: int64(len(all)), Page: int64(in.Page), Size: int64(in.Size)}
	from := min(in.Page*in.Size, len(all))
	for _, e := range all[from:min(from+in.Size, len(all))] {
		item := e.item
		item.Authors = append([]string{}, item.Authors...)
		sort.Slice(item.Authors, func(i, j int) bool { return strings.ToLower(item.Authors[i]) < strings.ToLower(item.Authors[j]) })
		if len(item.Authors) > 3 {
			item.Authors = item.Authors[:3]
		}
		item.Covers = []wire.DirectoryCover{}
		for _, r := range rows {
			if r.NameKey == e.key {
				if err := json.Unmarshal(r.Covers, &item.Covers); err != nil {
					return wire.DirectorySeriesPage{}, unavailable(err)
				}
				break
			}
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// A paper-only title is never offered here: there is nothing to open (ADR-0116).
// continueSQL picks what to continue among an author's or a series' visible, unfinished titles (ADR-0104): the one in
// progress that was used most recently, otherwise the first unread one in the order the page lists them. Abandoned
// titles are not offered, and Re-reading counts as in progress (ADR-0163).
const continueSQL = `WITH mine AS (
  SELECT b.* FROM title_rows($1) b
  WHERE b.edition_count + b.recording_count > 0 AND b.status NOT IN ('finished', 'abandoned')
    AND CASE WHEN $2::text = 'author' THEN EXISTS (SELECT 1 FROM unnest(b.authors) AS a(name) WHERE author_key(a.name) = author_key($3::text))
             ELSE lower(b.series_name) = lower($3::text) END
)
SELECT m.id, m.title, m.status, m.edition_count, ebook.at, audio.at
FROM mine m
LEFT JOIN LATERAL (SELECT max(s.captured_at) AS at FROM edition_position_state s JOIN editions e ON e.id = s.edition_id
  JOIN user_library_grants g ON g.library_id = e.library_id AND g.user_id = $1 WHERE s.user_id = $1 AND e.title_id = m.id) ebook ON true
LEFT JOIN LATERAL (SELECT max(s.captured_at) AS at FROM position_state s JOIN active_recordings r ON r.id = s.recording_id
  JOIN user_library_grants g ON g.library_id = r.library_id AND g.user_id = $1 WHERE s.user_id = $1 AND r.title_id = m.id) audio ON true
ORDER BY (m.status IN ('reading', 'rereading')) DESC, GREATEST(ebook.at, audio.at) DESC NULLS LAST,
         (m.series_name IS NULL OR btrim(m.series_name) = ''), lower(m.series_name), m.series_index NULLS LAST, lower(m.title), m.id
LIMIT 1`

// ContinueReading is the title to continue for an author or a series, by name ignoring case.
func (s *Service) ContinueReading(ctx context.Context, userID uuid.UUID, by, name string) (wire.ContinueReading, error) {
	var (
		id               uuid.UUID
		title, status    string
		editions         int64
		ebookAt, audioAt *time.Time
	)
	err := s.pool.QueryRow(ctx, continueSQL, userID, by, name).Scan(&id, &title, &status, &editions, &ebookAt, &audioAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return wire.ContinueReading{}, nil
	}
	if err != nil {
		return wire.ContinueReading{}, unavailable(err)
	}
	medium := "ebook"
	if editions == 0 || (audioAt != nil && (ebookAt == nil || audioAt.After(*ebookAt))) {
		medium = "audio"
	}
	state := "unread"
	if status == "reading" || status == "rereading" {
		state = "reading"
	}
	idText := id.String()
	return wire.ContinueReading{TitleID: &idText, Title: &title, Medium: &medium, State: &state}, nil
}
