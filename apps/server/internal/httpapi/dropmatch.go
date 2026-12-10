package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/bookdrop"
	"github.com/deranjer/ebooker/apps/server/internal/dropmatch"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// dropEntries reads the search terms and matches of the listed files (ADR-0161), and the server's source order, which
// picks the match shown.
func (a *API) dropEntries(ctx context.Context, files []bookdrop.File) (map[string]dropmatch.Entry, []string, error) {
	if a.DropMatch == nil {
		return nil, nil, nil
	}
	entries, err := a.DropMatch.Entries(ctx, files)
	if err != nil {
		return nil, nil, err
	}
	var order []string
	if a.Enricher != nil {
		st, err := a.Enricher.GetSettings(ctx)
		if err != nil {
			return nil, nil, err
		}
		order = st.ProviderOrder
	}
	return entries, order, nil
}

func dropSearchWire(t dropmatch.Terms) *wire.BookDropSearch {
	authors := t.Authors
	if authors == nil {
		authors = []string{}
	}
	return &wire.BookDropSearch{Title: t.Title, Authors: authors, ISBN: t.ISBN, ASIN: t.ASIN, From: t.From}
}

func dropMatchWire(e dropmatch.Entry, order []string) *wire.BookDropMatch {
	out := &wire.BookDropMatch{State: e.State, Rule: e.Rule}
	if m, ok := e.Shown(order); ok && e.State == dropmatch.StateMatched {
		out.Provider = m.Provider
		_ = json.Unmarshal(m.Fields[metadata.FieldTitle], &out.Title)
		_ = json.Unmarshal(m.Fields[metadata.FieldAuthors], &out.Authors)
		_ = json.Unmarshal(m.Fields[metadata.FieldPublished], &out.Published)
	}
	return out
}

// dropFileOut is one file of the listing after a change to its terms or match.
func (a *API) dropFileOut(ctx context.Context, rel string) (*bodyOut[wire.BookDropFile], error) {
	files, err := a.BookDrop.List(ctx)
	if err != nil {
		return nil, a.fail(ctx, err)
	}
	// The whole listing goes to dropEntries: it removes the rows of files it is not given.
	entries, order, err := a.dropEntries(ctx, files)
	if err != nil {
		return nil, a.fail(ctx, err)
	}
	for _, f := range files {
		if f.Rel != rel {
			continue
		}
		bf := wire.BookDropFile{Path: f.Rel, SizeBytes: f.Size, ModifiedAt: f.Modified.UTC().Format(time.RFC3339Nano), Ready: f.Ready}
		if e, ok := entries[rel]; ok {
			bf.Search, bf.Match = dropSearchWire(e.Terms), dropMatchWire(e, order)
		}
		return &bodyOut[wire.BookDropFile]{Body: bf}, nil
	}
	return nil, a.fail(ctx, apperr.ErrNotFound)
}

// dropReady checks that the book drop is on and the file is listed and ready.
func (a *API) dropReady(ctx context.Context, rels ...string) error {
	if err := a.requireBookDrop(ctx); err != nil {
		return err
	}
	if a.DropMatch == nil {
		return apperr.ErrUnavailable
	}
	return a.BookDrop.Ready(ctx, rels)
}

// registerDropMatch mounts search terms and matching for book drop files (ADR-0161). Changing terms or a match needs an
// administrator; searching with a library's sources also needs management of that library.
func (a *API) registerDropMatch(api huma.API) {
	type pathQuery struct {
		Path string `query:"path" required:"true" minLength:"1" maxLength:"4096"`
	}
	type pathBody struct {
		Path string `query:"path" required:"true" minLength:"1" maxLength:"4096"`
		Body wire.BookDropSearchWrite
	}

	st := adminOp(writeOp(op("setBookDropSearch", http.MethodPut, "/admin/book-drop/search",
		"Change what an online lookup of a book drop file searches for, or read it from the file again", "ingest")))
	st.Security = secured
	huma.Register(api, st, func(ctx context.Context, in *pathBody) (*bodyOut[wire.BookDropFile], error) {
		if err := a.dropReady(ctx, in.Path); err != nil {
			return nil, a.fail(ctx, err)
		}
		if _, _, err := a.dropEntries(ctx, mustList(ctx, a)); err != nil {
			return nil, a.fail(ctx, err)
		}
		t := dropmatch.Terms{Title: in.Body.Title, Authors: in.Body.Authors, ISBN: in.Body.ISBN, ASIN: in.Body.ASIN}
		if _, err := a.DropMatch.SetTerms(ctx, in.Path, t, in.Body.Reset); err != nil {
			return nil, a.fail(ctx, err)
		}
		return a.dropFileOut(ctx, in.Path)
	})

	cm := adminOp(writeOp(op("clearBookDropMatch", http.MethodDelete, "/admin/book-drop/match",
		"Drop a book drop file's match: it is imported with its own details", "ingest")))
	cm.Security = secured
	huma.Register(api, cm, func(ctx context.Context, in *pathQuery) (*bodyOut[wire.BookDropFile], error) {
		if err := a.dropReady(ctx, in.Path); err != nil {
			return nil, a.fail(ctx, err)
		}
		if _, err := a.DropMatch.Clear(ctx, in.Path); err != nil {
			return nil, a.fail(ctx, err)
		}
		return a.dropFileOut(ctx, in.Path)
	})

	am := adminOp(writeOp(op("autoMatchBookDrop", http.MethodPost, "/admin/libraries/{libraryId}/book-drop-matches",
		"Look up book drop files with the library's online sources and keep only clear matches (an identifier, or the exact title and every author)", "ingest")))
	am.Security = secured
	huma.Register(api, am, func(ctx context.Context, in *struct {
		LibraryID string `path:"libraryId" format:"uuid"`
		Body      wire.BookDropAutoMatch
	}) (*bodyOut[wire.BookDrop], error) {
		lib := mustUUID(in.LibraryID)
		if err := a.manage(ctx, lib); err != nil {
			return nil, err
		}
		if err := a.dropReady(ctx, in.Body.Files...); err != nil {
			return nil, a.fail(ctx, err)
		}
		files := mustList(ctx, a)
		if _, _, err := a.dropEntries(ctx, files); err != nil {
			return nil, a.fail(ctx, err)
		}
		for _, rel := range in.Body.Files {
			if _, err := a.DropMatch.AutoMatch(ctx, lib, rel); err != nil {
				return nil, a.fail(ctx, err)
			}
		}
		out := wire.BookDrop{Enabled: true, Files: []wire.BookDropFile{}}
		for _, rel := range in.Body.Files {
			f, err := a.dropFileOut(ctx, rel)
			if err != nil {
				return nil, err
			}
			out.Files = append(out.Files, f.Body)
		}
		return &bodyOut[wire.BookDrop]{Body: out}, nil
	})

	ps := adminOp(writeOp(op("searchBookDropProviders", http.MethodPost, "/admin/libraries/{libraryId}/book-drop-search",
		"Search the library's online sources with a book drop file's terms, to choose a match", "ingest")))
	ps.Security = secured
	huma.Register(api, ps, func(ctx context.Context, in *struct {
		LibraryID string `path:"libraryId" format:"uuid"`
		Body      wire.BookDropProviderSearch
	}) (*bodyOut[wire.BookDropProviderResults], error) {
		lib := mustUUID(in.LibraryID)
		if err := a.manage(ctx, lib); err != nil {
			return nil, err
		}
		if err := a.dropReady(ctx, in.Body.Path); err != nil {
			return nil, a.fail(ctx, err)
		}
		if _, _, err := a.dropEntries(ctx, mustList(ctx, a)); err != nil {
			return nil, a.fail(ctx, err)
		}
		res, t, err := a.DropMatch.Search(ctx, lib, in.Body.Path, in.Body.Fresh)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		allowed := editionProviderFields
		if dropmatch.IsAudio(in.Body.Path) {
			allowed = recordingProviderFields
		}
		return &bodyOut[wire.BookDropProviderResults]{Body: wire.BookDropProviderResults{
			Path: in.Body.Path, Enabled: res.Enabled, Providers: res.Providers,
			Query:   wire.ProviderQuery{Title: t.Title, Authors: t.Authors, ISBN: t.ISBN, ASIN: t.ASIN},
			Results: providerResultsWire(res, allowed)}}, nil
	})

	ch := adminOp(writeOp(op("chooseBookDropMatch", http.MethodPut, "/admin/libraries/{libraryId}/book-drop-match",
		"Take one search result as a book drop file's match", "ingest")))
	ch.Security = secured
	huma.Register(api, ch, func(ctx context.Context, in *struct {
		LibraryID string `path:"libraryId" format:"uuid"`
		Body      wire.BookDropChoose
	}) (*bodyOut[wire.BookDropFile], error) {
		lib := mustUUID(in.LibraryID)
		if err := a.manage(ctx, lib); err != nil {
			return nil, err
		}
		if err := a.dropReady(ctx, in.Body.Path); err != nil {
			return nil, a.fail(ctx, err)
		}
		if _, err := a.DropMatch.Choose(ctx, lib, in.Body.Path, in.Body.Provider, in.Body.CandidateID); err != nil {
			return nil, a.fail(ctx, err)
		}
		return a.dropFileOut(ctx, in.Body.Path)
	})
}

// mustList lists the drop folder; an error yields no files, which the caller's next step reports.
func mustList(ctx context.Context, a *API) []bookdrop.File {
	files, _ := a.BookDrop.List(ctx)
	return files
}
