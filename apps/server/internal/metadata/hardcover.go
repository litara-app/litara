package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// ProviderHardcover is the Hardcover GraphQL API (ADR-0087). It needs an operator token and is contacted only for
// libraries that list it.
const ProviderHardcover = "hardcover"

const hardcoverPath = "/v1/graphql"

// Hardcover looks books up by ISBN (the documented editions query) or by text (the documented search query).
// The text-search response shape follows the published documentation and has not been checked against the live service.
type Hardcover struct {
	HTTP
	Token string
	// Keys, when set, supplies the administrator's token (ADR-0132); it wins over Token.
	Keys *Keys
}

func (h Hardcover) token() string {
	if t := h.Keys.Get(ProviderHardcover); t != "" {
		return t
	}
	return strings.TrimSpace(h.Token)
}

// Configured reports whether a token is available; without one Hardcover is never contacted.
func (h Hardcover) Configured() bool { return h.token() != "" }

func (Hardcover) Name() string { return ProviderHardcover }

// authorization sends the token as Hardcover's page shows it, with a Bearer prefix when the operator left it off.
func (h Hardcover) authorization() string {
	t := h.token()
	if strings.HasPrefix(strings.ToLower(t), "bearer ") {
		return t
	}
	return "Bearer " + t
}

type hardcoverReply struct {
	Errors []json.RawMessage `json:"errors"`
	Data   json.RawMessage   `json:"data"`
}

func (h Hardcover) query(ctx context.Context, query string, vars map[string]any, data any) error {
	payload, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	var reply hardcoverReply
	code, err := h.post(ctx, hardcoverPath, payload, map[string]string{"authorization": h.authorization()}, &reply)
	if err != nil {
		return err
	}
	if code != http.StatusOK || len(reply.Errors) > 0 {
		return errors.New("provider returned an error") // never include the response: it can echo the request
	}
	return json.Unmarshal(reply.Data, data)
}

const hardcoverEditionQuery = `query($isbn: String!) {
  editions(where: {_or: [{isbn_13: {_eq: $isbn}}, {isbn_10: {_eq: $isbn}}]}, limit: 5) {
    id title subtitle isbn_13 isbn_10 pages release_date cached_image
    publisher { name }
    language { language }
    book { id slug title subtitle description rating ratings_count cached_tags cached_image contributions { author { name } } book_series { position series { name } } featured_book_series { position series { name } } }
  }
}`

const hardcoverSearchQuery = `query($q: String!) {
  search(query: $q, query_type: "book", per_page: 10, page: 1) { results }
}`

// maxHardcoverCandidates is how many text-search results are offered for review.
const maxHardcoverCandidates = 5

func (h Hardcover) Lookup(ctx context.Context, q Query) ([]Match, error) {
	switch {
	case q.ISBN != "":
		return h.byISBN(ctx, q.ISBN)
	case q.Title != "":
		return h.bySearch(ctx, q)
	}
	return nil, nil
}

func (h Hardcover) byISBN(ctx context.Context, isbn string) ([]Match, error) {
	var data struct {
		Editions []struct {
			ID          int                    `json:"id"`
			Title       string                 `json:"title"`
			Subtitle    string                 `json:"subtitle"`
			ISBN13      string                 `json:"isbn_13"`
			ISBN10      string                 `json:"isbn_10"`
			Pages       int                    `json:"pages"`
			ReleaseDate string                 `json:"release_date"`
			CachedImage json.RawMessage        `json:"cached_image"`
			Publisher   *struct{ Name string } `json:"publisher"`
			Language    *struct {
				Language string `json:"language"`
			} `json:"language"`
			Book *struct {
				ID            int             `json:"id"`
				Slug          string          `json:"slug"`
				Title         string          `json:"title"`
				Subtitle      string          `json:"subtitle"`
				Description   string          `json:"description"`
				Rating        json.Number     `json:"rating"`
				RatingsCount  int             `json:"ratings_count"`
				CachedTags    json.RawMessage `json:"cached_tags"`
				CachedImage   json.RawMessage `json:"cached_image"`
				Contributions []struct {
					Author *struct{ Name string } `json:"author"`
				} `json:"contributions"`
				BookSeries         []hardcoverSeriesOf `json:"book_series"`
				FeaturedBookSeries *hardcoverSeriesOf  `json:"featured_book_series"`
			} `json:"book"`
		} `json:"editions"`
	}
	if err := h.query(ctx, hardcoverEditionQuery, map[string]any{"isbn": isbn}, &data); err != nil {
		return nil, err
	}
	var out []Match
	for _, e := range data.Editions {
		f := Fields{}
		title := e.Title
		if e.Book != nil && strings.TrimSpace(e.Book.Title) != "" {
			title = e.Book.Title
		}
		if strings.TrimSpace(title) != "" {
			set(f, FieldTitle, title)
		}
		if e.Book != nil {
			var authors []string
			for _, c := range e.Book.Contributions {
				if c.Author != nil && strings.TrimSpace(c.Author.Name) != "" {
					authors = append(authors, c.Author.Name)
				}
			}
			if len(authors) > 0 {
				set(f, FieldAuthors, authors)
			}
			setDescription(f, e.Book.Description)
			setGenres(f, hardcoverGenres(e.Book.CachedTags))
			if r, err := e.Book.Rating.Float64(); err == nil {
				setRating(f, r, e.Book.RatingsCount)
			}
			if e.Book.ID > 0 {
				set(f, FieldHardcoverID, strconv.Itoa(e.Book.ID))
			}
			if s, ok := mainHardcoverSeries(e.Book.FeaturedBookSeries, e.Book.BookSeries); ok {
				setHardcoverSeries(f, s)
			}
		}
		// The edition's own subtitle wins over the book's.
		subtitle := e.Subtitle
		if strings.TrimSpace(subtitle) == "" && e.Book != nil {
			subtitle = e.Book.Subtitle
		}
		setSubtitle(f, subtitle)
		if e.Language != nil {
			if code := languageCode(e.Language.Language); code != "" {
				set(f, FieldLanguage, code)
			}
		}
		if e.Publisher != nil && strings.TrimSpace(e.Publisher.Name) != "" && len([]rune(e.Publisher.Name)) <= 512 {
			set(f, FieldPublisher, strings.TrimSpace(e.Publisher.Name))
		}
		if publishedRe.MatchString(e.ReleaseDate) {
			set(f, FieldPublished, e.ReleaseDate)
		}
		if e.Pages >= 1 && e.Pages <= 100000 {
			set(f, FieldPageCount, e.Pages)
		}
		for _, x := range []string{e.ISBN13, e.ISBN10} {
			if isbnRE.MatchString(x) {
				set(f, FieldISBN, strings.ToUpper(x))
				break
			}
		}
		id := "edition:" + itoa(e.ID)
		// The edition's own cover wins over the book's.
		cover := cachedImageURL(e.CachedImage)
		if cover == "" && e.Book != nil {
			cover = cachedImageURL(e.Book.CachedImage)
		}
		m := Match{Provider: ProviderHardcover, ID: id, ByIdentifier: true, Fields: f, CoverURL: coverAddress(cover)}
		if e.Book != nil {
			m.Series = hardcoverSeriesPlaces(e.Book.FeaturedBookSeries, e.Book.BookSeries)
		}
		out = append(out, m)
	}
	return out, nil
}

type hardcoverDocument struct {
	ID          json.Number `json:"id"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	// The fields below are read leniently (see loose): a value of a type they do not expect is skipped, so it cannot
	// fail the whole search.
	Subtitle               json.RawMessage `json:"subtitle"`
	Genres                 json.RawMessage `json:"genres"`
	Rating                 json.RawMessage `json:"rating"`
	RatingsCount           json.RawMessage `json:"ratings_count"`
	Pages                  json.RawMessage `json:"pages"`
	ReleaseDate            json.RawMessage `json:"release_date"`
	AuthorNames            []string        `json:"author_names"`
	SeriesNames            []string        `json:"series_names"`
	FeaturedSeriesPosition *float64        `json:"featured_series_position"`
	// FeaturedSeries is the series Hardcover features the book in, with its position and a nested series.
	FeaturedSeries json.RawMessage `json:"featured_series"`
	// Image is the book's cover, {"url": ...} like a record's cached_image.
	Image json.RawMessage `json:"image"`
}

// hardcoverSeriesOf is one series a book is in: a book record's book_series and featured_book_series, and a search
// hit's featured_series, all have this shape.
type hardcoverSeriesOf struct {
	Position *float64               `json:"position"`
	Series   *struct{ Name string } `json:"series"`
}

func (s *hardcoverSeriesOf) named() bool {
	return s != nil && s.Series != nil && strings.TrimSpace(s.Series.Name) != ""
}

// mainHardcoverSeries picks the series a book's series fields are filled from. A book in several series (1633 is in
// Ring of Fire Main Line Novels, Assiti Shards and 1632 Universe) takes the one Hardcover features, which is the one its
// own book page shows. Without a featured series, only a book in exactly one series has one; otherwise it is ambiguous.
func mainHardcoverSeries(featured *hardcoverSeriesOf, all []hardcoverSeriesOf) (hardcoverSeriesOf, bool) {
	if featured.named() {
		return *featured, true
	}
	if len(all) == 1 && all[0].named() {
		return all[0], true
	}
	return hardcoverSeriesOf{}, false
}

// hardcoverSeriesPlaces lists every series a book is in, the featured one first and the rest in Hardcover's order,
// each once (ADR-0173). Without a featured series, a book in several lists them all and none fills the series fields.
func hardcoverSeriesPlaces(featured *hardcoverSeriesOf, all []hardcoverSeriesOf) []SeriesPlace {
	var out []SeriesPlace
	seen := map[string]bool{}
	add := func(s *hardcoverSeriesOf) {
		if !s.named() {
			return
		}
		name := strings.TrimSpace(s.Series.Name)
		if len([]rune(name)) > 512 || seen[strings.ToLower(name)] || len(out) >= maxSeriesPlaces {
			return
		}
		seen[strings.ToLower(name)] = true
		p := SeriesPlace{Name: name}
		if s.Position != nil && *s.Position >= 0 {
			n := *s.Position
			p.Number = &n
		}
		out = append(out, p)
	}
	add(featured)
	for i := range all {
		add(&all[i])
	}
	return out
}

// maxSeriesPlaces caps how many series one result lists.
const maxSeriesPlaces = 20

func setHardcoverSeries(f Fields, s hardcoverSeriesOf) {
	set(f, FieldSeriesName, strings.TrimSpace(s.Series.Name))
	if s.Position != nil && *s.Position >= 0 {
		set(f, FieldSeriesIndex, *s.Position)
	}
}

func (h Hardcover) searchBooks(ctx context.Context, text string) ([]hardcoverDocument, error) {
	var data struct {
		Search struct {
			Results struct {
				Hits []struct {
					Document hardcoverDocument `json:"document"`
				} `json:"hits"`
			} `json:"results"`
		} `json:"search"`
	}
	if err := h.query(ctx, hardcoverSearchQuery, map[string]any{"q": text}, &data); err != nil {
		return nil, err
	}
	var out []hardcoverDocument
	for _, hit := range data.Search.Results.Hits {
		out = append(out, hit.Document)
	}
	return out, nil
}

// How well a search hit agrees with the book asked for, best first.
const (
	hitSameTitle    = iota // the same title and, when the query has authors, a shared author
	hitSubtitleOnly        // as above, but only one of the two titles has a subtitle
	hitOther
)

// hardcoverAgreement ranks a hit. It only orders results for a person to review; it never makes one an identifier
// match (ADR-0060).
func hardcoverAgreement(q Query, d hardcoverDocument) int {
	if len(q.Authors) > 0 && !slices.ContainsFunc(d.AuthorNames, func(name string) bool {
		return norm(name) != "" && slices.ContainsFunc(q.Authors, func(a string) bool { return norm(a) == norm(name) })
	}) {
		return hitOther
	}
	want, got := norm(q.Title), norm(d.Title)
	if want == "" || got == "" {
		return hitOther
	}
	if want == got {
		return hitSameTitle
	}
	// Two titles that share only the part before the colon, as books of a franchise do, are different books.
	if head, _, found := strings.Cut(q.Title, ":"); found && norm(head) == got {
		return hitSubtitleOnly
	}
	if head, _, found := strings.Cut(d.Title, ":"); found && norm(head) == want {
		return hitSubtitleOnly
	}
	return hitOther
}

// searchHits searches the title alone first: adding the author to the text can push the book itself out of the results,
// behind sequels, collections and study guides. The author is added in a second search only when the first has no hit
// that agrees with the title and authors. Agreeing hits come first; the provider's order is otherwise kept. When
// nothing agrees, the title-and-author results lead, so a differently spelled name can still be reviewed.
func (h Hardcover) searchHits(ctx context.Context, q Query) ([]hardcoverDocument, error) {
	rank := func(docs []hardcoverDocument) {
		slices.SortStableFunc(docs, func(a, b hardcoverDocument) int {
			return hardcoverAgreement(q, a) - hardcoverAgreement(q, b)
		})
	}
	docs, err := h.searchBooks(ctx, q.Title)
	if err != nil {
		return nil, err
	}
	rank(docs)
	agreed := len(docs) > 0 && hardcoverAgreement(q, docs[0]) != hitOther
	if !agreed && len(q.Authors) > 0 && strings.TrimSpace(q.Authors[0]) != "" {
		// A failure here fails the whole lookup, so an incomplete result is never cached or recorded.
		more, err := h.searchBooks(ctx, q.Title+" "+q.Authors[0])
		if err != nil {
			return nil, err
		}
		docs = append(more, docs...)
		rank(docs)
		seen := map[json.Number]bool{}
		docs = slices.DeleteFunc(docs, func(d hardcoverDocument) bool {
			repeat := seen[d.ID]
			seen[d.ID] = true
			return repeat
		})
	}
	if len(docs) > maxHardcoverCandidates {
		docs = docs[:maxHardcoverCandidates]
	}
	return docs, nil
}

func (h Hardcover) bySearch(ctx context.Context, q Query) ([]Match, error) {
	docs, err := h.searchHits(ctx, q)
	if err != nil {
		return nil, err
	}
	var out []Match
	for _, d := range docs {
		f := Fields{}
		if strings.TrimSpace(d.Title) != "" {
			set(f, FieldTitle, d.Title)
		}
		if len(d.AuthorNames) > 0 {
			set(f, FieldAuthors, d.AuthorNames)
		}
		setSubtitle(f, loose[string](d.Subtitle))
		setDescription(f, d.Description)
		setGenres(f, loose[[]string](d.Genres))
		setRating(f, loose[float64](d.Rating), loose[int](d.RatingsCount))
		if pages := loose[int](d.Pages); pages >= 1 && pages <= 100000 {
			set(f, FieldPageCount, pages)
		}
		if date := loose[string](d.ReleaseDate); publishedRe.MatchString(date) {
			set(f, FieldPublished, date)
		}
		featured := loose[*hardcoverSeriesOf](d.FeaturedSeries)
		if featured.named() && featured.Position == nil {
			featured.Position = d.FeaturedSeriesPosition
		}
		// A search hit gives a number only for its featured series, so the others carry none (except a book in exactly
		// one series, whose number is that one's).
		var all []hardcoverSeriesOf
		for _, name := range d.SeriesNames {
			s := hardcoverSeriesOf{Series: &struct{ Name string }{name}}
			if len(d.SeriesNames) == 1 || featured.named() && strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(featured.Series.Name)) {
				s.Position = d.FeaturedSeriesPosition
			}
			all = append(all, s)
		}
		if s, ok := mainHardcoverSeries(featured, all); ok {
			setHardcoverSeries(f, s)
		}
		out = append(out, Match{Provider: ProviderHardcover, ID: "book:" + d.ID.String(), Fields: f, CoverURL: coverAddress(cachedImageURL(d.Image)),
			Series: hardcoverSeriesPlaces(featured, all)})
	}
	return out, nil
}

// loose decodes raw as T, or gives T's zero value when raw is missing, null or of another type.
func loose[T any](raw json.RawMessage) T {
	var v T
	if len(raw) > 0 && json.Unmarshal(raw, &v) != nil {
		var zero T
		return zero
	}
	return v
}

func setSubtitle(f Fields, text string) {
	if x := strings.TrimSpace(text); x != "" && len([]rune(x)) <= 4096 {
		set(f, FieldSubtitle, x)
	}
}

func setGenres(f Fields, genres []string) {
	if g := cleanList(genres, 10); len(g) > 0 {
		set(f, FieldGenres, g)
	}
}

// setRating keeps a rating only with the count behind it, on the same 0 to 5 scale as the other sources.
func setRating(f Fields, rating float64, count int) {
	if rating > 0 && rating <= 5 && count > 0 && count <= 1000000000 {
		set(f, FieldPublicRating, rating)
		set(f, FieldPublicRatingCount, count)
	}
}

// hardcoverGenres reads the genre tags of a book's cached_tags, most-tagged first, such as
// {"Genre": [{"tag": "Fantasy"}, ...], "Mood": [...]}. Anything else in it, or a shape it does not expect, is ignored.
func hardcoverGenres(raw json.RawMessage) []string {
	var tags map[string][]struct {
		Tag string `json:"tag"`
	}
	if json.Unmarshal(raw, &tags) != nil {
		return nil
	}
	var out []string
	for _, t := range tags["Genre"] {
		out = append(out, t.Tag)
	}
	return out
}

func setDescription(f Fields, text string) {
	if text = strings.TrimSpace(text); text != "" {
		if r := []rune(text); len(r) > MaxDescription {
			text = string(r[:MaxDescription])
		}
		set(f, FieldDescription, text)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }
