package dropmatch

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/bookdrop"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/reading"
)

// Match states of a drop file.
const (
	StateNone    = "none"     // not looked up, or the administrator chose to keep the file's own details
	StateMatched = "matched"  // a match will be applied after import
	StateChoose  = "choose"   // candidates were found, none clear enough to take without a person
	StateNoMatch = "no_match" // no source had anything
	StateFailed  = "failed"   // every source that answered failed
)

// Rules by which a match was made.
const (
	RuleIdentifier  = "identifier"
	RuleTitleAuthor = "title_author"
	RuleChosen      = "chosen"
)

// pendingTTL is how long a carried match waits for its file to reach the catalog.
const pendingTTL = 14 * 24 * time.Hour

// Service keeps search terms and matches of drop files and applies them after import.
type Service struct {
	Pool      *pgxpool.Pool
	Drop      *bookdrop.Service
	Enricher  *metadata.Enricher
	Reading   *reading.Service
	Inspector Inspector // nil reads audio files by name only
	Log       *slog.Logger
}

// Entry is one drop file's terms and match.
type Entry struct {
	Terms   Terms
	State   string
	Rule    string
	Matches map[string]metadata.Match
}

// Shown is the match a person sees: the first source, in the server's order, of those matched.
func (e Entry) Shown(order []string) (metadata.Match, bool) {
	for _, p := range order {
		if m, ok := e.Matches[p]; ok {
			return m, true
		}
	}
	for _, m := range e.Matches { // a source no longer in the order
		return m, true
	}
	return metadata.Match{}, false
}

type row struct {
	Rel     string
	Size    int64
	Mtime   time.Time
	Entry   Entry
	present bool
}

func (s *Service) load(ctx context.Context, rel string) (row, error) {
	var r row
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT rel_path, size_bytes, mtime, query_title, query_authors, query_isbn, query_asin, query_from,
		match_state, COALESCE(match_rule, ''), matches FROM book_drop_files WHERE rel_path = $1`, rel).
		Scan(&r.Rel, &r.Size, &r.Mtime, &r.Entry.Terms.Title, &r.Entry.Terms.Authors, &r.Entry.Terms.ISBN, &r.Entry.Terms.ASIN,
			&r.Entry.Terms.From, &r.Entry.State, &r.Entry.Rule, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	r.present = true
	r.Entry.Matches = map[string]metadata.Match{}
	_ = json.Unmarshal(raw, &r.Entry.Matches)
	return r, nil
}

func (s *Service) save(ctx context.Context, rel string, size int64, mtime time.Time, e Entry) error {
	if e.Matches == nil {
		e.Matches = map[string]metadata.Match{}
	}
	if e.Terms.Authors == nil {
		e.Terms.Authors = []string{}
	}
	raw, err := json.Marshal(e.Matches)
	if err != nil {
		return err
	}
	var rule *string
	if e.Rule != "" {
		rule = &e.Rule
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO book_drop_files (rel_path, size_bytes, mtime, query_title, query_authors, query_isbn, query_asin,
		query_from, match_state, match_rule, matches, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now())
		ON CONFLICT (rel_path) DO UPDATE SET size_bytes = EXCLUDED.size_bytes, mtime = EXCLUDED.mtime, query_title = EXCLUDED.query_title,
		query_authors = EXCLUDED.query_authors, query_isbn = EXCLUDED.query_isbn, query_asin = EXCLUDED.query_asin,
		query_from = EXCLUDED.query_from, match_state = EXCLUDED.match_state, match_rule = EXCLUDED.match_rule,
		matches = EXCLUDED.matches, updated_at = now()`,
		rel, size, mtime, e.Terms.Title, e.Terms.Authors, e.Terms.ISBN, e.Terms.ASIN, e.Terms.From, e.State, rule, raw)
	return err
}

// Entries returns the terms and match of each ready file, reading a file that is new or changed since it was read.
// Rows of files that left the drop folder are removed. A file still arriving is not read.
func (s *Service) Entries(ctx context.Context, files []bookdrop.File) (map[string]Entry, error) {
	out := map[string]Entry{}
	root, err := s.Drop.Path()
	if err != nil {
		return nil, err
	}
	keep := make([]string, 0, len(files))
	for _, f := range files {
		keep = append(keep, f.Rel)
		if !f.Ready {
			continue
		}
		r, err := s.load(ctx, f.Rel)
		if err != nil {
			return nil, err
		}
		mtime := f.Modified.UTC().Truncate(time.Microsecond)
		if r.present && r.Size == f.Size && r.Mtime.Equal(mtime) {
			out[f.Rel] = r.Entry
			continue
		}
		e := Entry{Terms: ReadTerms(ctx, filepath.Join(root, filepath.FromSlash(f.Rel)), f.Rel, s.Inspector), State: StateNone}
		if r.present && r.Entry.Terms.From == FromEdited { // typed terms survive a file that was replaced
			e.Terms = r.Entry.Terms
		}
		if err := s.save(ctx, f.Rel, f.Size, mtime, e); err != nil {
			return nil, err
		}
		out[f.Rel] = e
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM book_drop_files WHERE NOT (rel_path = ANY($1))`, keep); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) entry(ctx context.Context, rel string) (row, error) {
	r, err := s.load(ctx, rel)
	if err != nil {
		return r, err
	}
	if !r.present {
		return r, apperr.New(http.StatusConflict, "book_drop_file_unread", "This file has not been read yet; try again in a moment.")
	}
	return r, nil
}

// SetTerms stores typed search terms, which drop any match made with the old ones. reset reads them from the file
// again.
func (s *Service) SetTerms(ctx context.Context, rel string, t Terms, reset bool) (Entry, error) {
	r, err := s.entry(ctx, rel)
	if err != nil {
		return Entry{}, err
	}
	if reset {
		root, err := s.Drop.Path()
		if err != nil {
			return Entry{}, err
		}
		t = ReadTerms(ctx, filepath.Join(root, filepath.FromSlash(rel)), rel, s.Inspector)
	} else {
		t = clean(t)
		if t.Title == "" && t.ISBN == "" && t.ASIN == "" {
			return Entry{}, apperr.Validation("Give a title, an ISBN or an ASIN to search for.")
		}
		t.From = FromEdited
	}
	e := Entry{Terms: t, State: StateNone}
	return e, s.save(ctx, rel, r.Size, r.Mtime, e)
}

func clean(t Terms) Terms {
	t.Title = strings.TrimSpace(t.Title)
	authors := []string{}
	for _, a := range t.Authors {
		if a = strings.TrimSpace(a); a != "" && !slices.Contains(authors, a) {
			authors = append(authors, a)
		}
	}
	t.Authors = authors
	t.ISBN, _ = metadata.SplitIdentifier(t.ISBN)
	_, t.ASIN = metadata.SplitIdentifier(t.ASIN)
	return t
}

// Search looks the file up with its terms in the library's sources, for a person to choose from.
func (s *Service) Search(ctx context.Context, lib uuid.UUID, rel string, fresh bool) (metadata.SearchOutcome, Terms, error) {
	r, err := s.entry(ctx, rel)
	if err != nil {
		return metadata.SearchOutcome{}, Terms{}, err
	}
	res, err := s.Enricher.Search(ctx, lib, r.Entry.Terms.Query(), metadata.SearchOptions{Audio: IsAudio(rel), Fresh: fresh})
	return res, r.Entry.Terms, err
}

// AutoMatch looks up each file and takes a match only by the full scan's rule (ADR-0133): one consistent identifier
// match, else a candidate with the exact title and every author. The title-and-author case applies whatever the
// library's Auto-fill setting is, because asking for auto-match is the administrator's choice (ADR-0161). A file with
// candidates but no clear match is left for a person to choose.
func (s *Service) AutoMatch(ctx context.Context, lib uuid.UUID, rel string) (Entry, error) {
	r, err := s.entry(ctx, rel)
	if err != nil {
		return Entry{}, err
	}
	e := r.Entry
	q := e.Terms.Query()
	if strings.TrimSpace(q.Title) == "" && q.ISBN == "" && q.ASIN == "" {
		e.State, e.Rule, e.Matches = StateNoMatch, "", nil
		return e, s.save(ctx, rel, r.Size, r.Mtime, e)
	}
	res, err := s.Enricher.Search(ctx, lib, q, metadata.SearchOptions{Audio: IsAudio(rel)})
	if err != nil {
		return Entry{}, err
	}
	if !res.Enabled {
		return Entry{}, apperr.New(http.StatusConflict, "no_online_sources", "This library has no online source turned on. Turn one on in Setup › Metadata.")
	}
	res.TitleMatch = true
	accepted := metadata.AcceptedMatches(res, q, "")
	e.Matches, e.Rule = nil, ""
	switch {
	case len(accepted) > 0:
		e.State, e.Matches, e.Rule = StateMatched, accepted, RuleTitleAuthor
		for _, m := range accepted {
			if m.ByIdentifier {
				e.Rule = RuleIdentifier
			}
		}
	default:
		e.State = StateNoMatch
		failed, answered := false, false
		for _, x := range res.Results {
			if len(x.Candidates) > 0 {
				e.State = StateChoose
			}
			failed = failed || x.Status == "unavailable"
			answered = answered || x.Status == "ok" || x.Status == "no_match"
		}
		if e.State == StateNoMatch && failed && !answered {
			e.State = StateFailed
		}
	}
	return e, s.save(ctx, rel, r.Size, r.Mtime, e)
}

// Choose takes one candidate of a search with the file's terms. The search is repeated, from the short-lived cache,
// so the stored match is what the source returned, never values sent by the client.
func (s *Service) Choose(ctx context.Context, lib uuid.UUID, rel, provider, id string) (Entry, error) {
	res, _, err := s.Search(ctx, lib, rel, false)
	if err != nil {
		return Entry{}, err
	}
	for _, x := range res.Results {
		if x.Provider != provider {
			continue
		}
		for _, c := range x.Candidates {
			if c.ID == id {
				r, err := s.entry(ctx, rel)
				if err != nil {
					return Entry{}, err
				}
				e := r.Entry
				e.State, e.Rule, e.Matches = StateMatched, RuleChosen, map[string]metadata.Match{provider: c.Match}
				return e, s.save(ctx, rel, r.Size, r.Mtime, e)
			}
		}
	}
	return Entry{}, apperr.New(http.StatusConflict, "candidate_gone", "That result is no longer offered; search again.")
}

// Clear drops the match: the file is imported with its own details.
func (s *Service) Clear(ctx context.Context, rel string) (Entry, error) {
	r, err := s.entry(ctx, rel)
	if err != nil {
		return Entry{}, err
	}
	e := r.Entry
	e.State, e.Rule, e.Matches = StateNone, "", nil
	return e, s.save(ctx, rel, r.Size, r.Mtime, e)
}

// ApplyPending applies the matches that imports carried into the library to the books a scan has since added. A match
// whose file has not reached the catalog waits; after two weeks it is dropped.
func (s *Service) ApplyPending(ctx context.Context, lib uuid.UUID) (applied int, err error) {
	rows, err := s.Pool.Query(ctx, `SELECT p.target_rel, p.matches, p.created_at, o.file_id, e.id, rf.recording_id
		FROM book_drop_pending p
		LEFT JOIN file_observations o ON o.library_id = p.library_id AND o.rel_path = p.target_rel AND NOT o.missing
		LEFT JOIN editions e ON e.file_id = o.file_id
		LEFT JOIN recording_files rf ON rf.file_id = o.file_id
		WHERE p.library_id = $1`, lib)
	if err != nil {
		return 0, err
	}
	type pending struct {
		rel       string
		matches   map[string]metadata.Match
		created   time.Time
		edition   *uuid.UUID
		recording *uuid.UUID
	}
	var list []pending
	for rows.Next() {
		var p pending
		var raw []byte
		var file *uuid.UUID
		if err := rows.Scan(&p.rel, &raw, &p.created, &file, &p.edition, &p.recording); err != nil {
			rows.Close()
			return 0, err
		}
		_ = json.Unmarshal(raw, &p.matches)
		list = append(list, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(list) == 0 {
		return 0, nil
	}
	settings, err := s.Enricher.GetSettings(ctx)
	if err != nil {
		return 0, err
	}
	overrides, err := s.Enricher.LibraryRules(ctx, lib)
	if err != nil {
		return 0, err
	}
	rules := metadata.WithOverrides(settings.Rules, overrides)
	for _, p := range list {
		if p.edition == nil && p.recording == nil {
			if time.Since(p.created) > pendingTTL {
				_, _ = s.Pool.Exec(ctx, `DELETE FROM book_drop_pending WHERE library_id = $1 AND target_rel = $2`, lib, p.rel)
			}
			continue
		}
		var aerr error
		if p.edition != nil {
			_, aerr = s.Reading.ApplyScan(ctx, *p.edition, picks(rules, settings.ProviderOrder, p.matches, metadata.EditionScanFields))
		} else {
			_, aerr = s.Enricher.ApplyScan(ctx, *p.recording, picks(rules, settings.ProviderOrder, p.matches, metadata.ScanFields))
		}
		if aerr != nil && !errors.Is(aerr, apperr.ErrNotFound) {
			s.log().Warn("book drop match not applied", "library_id", lib, "path", p.rel, "error", aerr)
			continue
		}
		if _, err := s.Pool.Exec(ctx, `DELETE FROM book_drop_pending WHERE library_id = $1 AND target_rel = $2`, lib, p.rel); err != nil {
			return applied, err
		}
		applied++
	}
	return applied, nil
}

// picks are the field rules' choices from the match, each allowed to replace what the file said: the administrator
// matched this book on purpose. A rule that is off stays off, and no mode replaces a person's edit or lock.
func picks(rules []metadata.FieldRule, order []string, matches map[string]metadata.Match, fields []string) map[string]metadata.Pick {
	order = slices.Clone(order)
	extra := []string{}
	for p := range matches {
		if !slices.Contains(order, p) {
			extra = append(extra, p)
		}
	}
	slices.Sort(extra)
	order = append(order, extra...)
	out := metadata.PickFields(rules, order, matches, fields)
	for f, p := range out {
		p.Mode = metadata.ModeReplaceFile
		out[f] = p
	}
	return out
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}
