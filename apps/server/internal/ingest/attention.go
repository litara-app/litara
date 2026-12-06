package ingest

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

const chapterNamesShown = 8

// Attention lists the open questions of the given libraries, oldest first, with the names of the books and files each
// one is about, so that it can be answered without knowing an identifier (ADR-0134).
func (s *Scanner) Attention(ctx context.Context, libs []uuid.UUID, page, size int) (wire.AttentionList, error) {
	out := wire.AttentionList{Items: []wire.AttentionItem{}, Page: page, Size: size}
	if len(libs) == 0 {
		return out, nil
	}
	q := sqlcgen.New(s.Pool)
	total, err := q.CountAttentionItems(ctx, libs)
	if err != nil {
		return out, apperr.ErrUnavailable
	}
	out.Total = int(total)
	rows, err := q.ListAttentionItems(ctx, sqlcgen.ListAttentionItemsParams{LibraryIds: libs, PageSize: int32(size), PageOffset: int32(page * size)})
	if err != nil {
		return out, apperr.ErrUnavailable
	}
	waiting := map[uuid.UUID]map[string][]member{}
	for _, r := range rows {
		item := wire.AttentionItem{ID: r.ID.String(), LibraryID: r.LibraryID.String(), LibraryName: r.LibraryName,
			CreatedAt: r.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z"), Situation: "unknown", Subject: subjectName(r.SubjectKey)}
		var reason struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(r.Candidates, &reason)
		item.Reason = reason.Reason
		switch {
		case r.Kind == "move":
			describeMove(&item, r.Candidates)
		case r.Kind == "grouping" && (strings.HasPrefix(r.SubjectKey, "title:") || strings.HasPrefix(r.SubjectKey, "edition-title:")):
			s.describeSameBook(ctx, q, r.LibraryID, r.SubjectKey, r.Candidates, &item)
		case r.Kind == "ordering" || r.Kind == "grouping":
			if waiting[r.LibraryID] == nil {
				if waiting[r.LibraryID], err = s.ungrouped(ctx, q, r.LibraryID); err != nil {
					return out, apperr.ErrUnavailable
				}
			}
			_, _, prior, err := s.recordingAt(ctx, q, r.LibraryID, r.SubjectKey)
			if err != nil {
				return out, apperr.ErrUnavailable
			}
			describeFolder(&item, r.Kind, prior, waiting[r.LibraryID][r.SubjectKey], r.Candidates)
		case r.Kind == "association":
			s.describeAssociation(ctx, q, r.LibraryID, r.Candidates, &item)
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// subjectName turns a stored key into the folder or file it names.
func subjectName(key string) string {
	folder, album, separated := strings.Cut(key, albumSep)
	folder = strings.TrimPrefix(strings.TrimPrefix(folder, "dir:"), "file:")
	if separated {
		return folder + " (album: " + album + ")"
	}
	return folder
}

func describeMove(item *wire.AttentionItem, raw []byte) {
	var c moveCandidates
	if json.Unmarshal(raw, &c) != nil || len(c.MissingPaths) == 0 || len(c.MissingPaths) != len(c.MissingFiles) {
		return
	}
	item.Situation, item.Subject, item.NewPaths = "moved_file", c.MissingPaths[0], c.NewPaths
	for i, p := range c.MissingPaths {
		item.Files = append(item.Files, wire.AttentionFile{Path: p, FileID: c.MissingFiles[i]})
	}
}

// describeFolder lists a folder's files in the order their names suggest, with the tags that disagree.
func describeFolder(item *wire.AttentionItem, kind string, prior, fresh []member, raw []byte) {
	item.Situation = "audio_order"
	if kind == "grouping" {
		item.Situation = "mixed_albums"
		item.CanSeparate = len(fresh) > 0 && !slices.ContainsFunc(fresh, func(m member) bool { return tagOf(m.Tags, "album") == "" })
	}
	if len(fresh) == 0 { // the files moved on since the question was asked; show what it was about
		var c struct {
			Files []string `json:"files"`
		}
		_ = json.Unmarshal(raw, &c)
		for _, p := range c.Files {
			item.Files = append(item.Files, wire.AttentionFile{Path: p})
		}
		return
	}
	all := append(append([]member(nil), prior...), fresh...)
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Disc != all[j].Disc {
			return all[i].Disc < all[j].Disc
		}
		return compareKeys(naturalKey(path.Base(all[i].Rel)), naturalKey(path.Base(all[j].Rel))) < 0
	})
	for _, m := range all {
		item.Files = append(item.Files, wire.AttentionFile{Path: m.Rel, Album: tagOf(m.Tags, "album"), Track: tagOf(m.Tags, "track", "tracknumber")})
	}
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func bookByTitle(ctx context.Context, q *sqlcgen.Queries, raw string) (wire.AttentionBook, bool) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return wire.AttentionBook{}, false
	}
	t, err := q.AttentionBookByTitle(ctx, id)
	if err != nil {
		return wire.AttentionBook{}, false
	}
	return wire.AttentionBook{TitleID: t.TitleID.String(), Title: t.Title, Authors: nonNil(t.Authors), Formats: t.Formats, Path: t.RelPath}, true
}

func (s *Scanner) describeSameBook(ctx context.Context, q *sqlcgen.Queries, lib uuid.UUID, key string, raw []byte, item *wire.AttentionItem) {
	item.Situation = "same_book"
	var c struct {
		New      string   `json:"newTitle"`
		Existing []string `json:"existingTitles"`
	}
	_ = json.Unmarshal(raw, &c)
	if fid, ok := strings.CutPrefix(key, "edition-title:"); ok {
		item.Subject = ""
		if id, err := uuid.Parse(fid); err == nil {
			if ed, err := q.GetEditionByFileID(ctx, id); err == nil {
				if e, err := q.AttentionEdition(ctx, sqlcgen.AttentionEditionParams{ID: ed.ID, LibraryID: lib}); err == nil {
					item.Subject = e.RelPath
				}
			}
		}
	} else {
		item.Subject = subjectName(strings.TrimPrefix(key, "title:"))
	}
	if b, ok := bookByTitle(ctx, q, c.New); ok {
		b.Path = item.Subject
		item.Book = &b
		if item.Subject == "" {
			item.Subject = b.Title
		}
	}
	for _, id := range c.Existing {
		if b, ok := bookByTitle(ctx, q, id); ok {
			item.Books = append(item.Books, b)
		}
	}
}

func (s *Scanner) describeAssociation(ctx context.Context, q *sqlcgen.Queries, lib uuid.UUID, raw []byte, item *wire.AttentionItem) {
	var c associationCandidates
	if json.Unmarshal(raw, &c) != nil {
		return
	}
	recording := func(raw string) (wire.AttentionBook, bool) {
		id, err := uuid.Parse(raw)
		if err != nil {
			return wire.AttentionBook{}, false
		}
		r, err := q.AttentionRecording(ctx, sqlcgen.AttentionRecordingParams{ID: id, LibraryID: lib})
		if err != nil {
			return wire.AttentionBook{}, false
		}
		return wire.AttentionBook{TitleID: r.TitleID.String(), Title: r.Title, Authors: nonNil(r.Authors), Formats: []string{"audiobook"}, Path: r.RelPath, RecordingID: raw}, true
	}
	if c.Sidecar != "" {
		item.Situation, item.Subject = "sidecar_unowned", c.Sidecar
		for _, id := range c.Recordings {
			if b, ok := recording(id); ok {
				item.Books = append(item.Books, b)
			}
		}
		for _, raw := range c.Editions {
			id, err := uuid.Parse(raw)
			if err != nil {
				continue
			}
			if e, err := q.AttentionEdition(ctx, sqlcgen.AttentionEditionParams{ID: id, LibraryID: lib}); err == nil {
				item.Books = append(item.Books, wire.AttentionBook{TitleID: e.TitleID.String(), Title: e.Title, Authors: nonNil(e.Authors), Formats: []string{e.Format}, Path: e.RelPath, EditionID: raw})
			}
		}
		if len(item.Books) > 0 {
			item.Situation = "sidecar_owner"
		}
		return
	}
	item.Situation = "chapter_lists"
	if b, ok := recording(c.Recording); ok {
		item.Book, item.Subject = &b, b.Title
	}
	root := ""
	if cfg, err := q.GetLibraryConfig(ctx, lib); err == nil {
		root, _ = CanonicalRoot(cfg.RootPath)
	}
	for _, p := range c.Candidates {
		list := wire.AttentionChapterList{Path: p, Chapters: []string{}}
		abs := filepath.Join(root, filepath.FromSlash(p))
		if root != "" && within(root, abs) {
			if data, err := os.ReadFile(abs); err == nil {
				if tracks, err := ParseCue(data); err == nil {
					list.Total = len(tracks)
					for _, t := range tracks[:min(len(tracks), chapterNamesShown)] {
						list.Chapters = append(list.Chapters, t.Title)
					}
				}
			}
		}
		item.ChapterLists = append(item.ChapterLists, list)
	}
}
