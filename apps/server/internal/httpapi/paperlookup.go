package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// paperProviderFields are the fields a paper-only title can edit; an ISBN stays on its copy (ADR-0116, ADR-0162).
var paperProviderFields = func() map[string]bool {
	out := map[string]bool{}
	for _, f := range []string{metadata.FieldTitle, metadata.FieldAuthors, metadata.FieldSeriesName, metadata.FieldSeriesIndex,
		metadata.FieldPublisher, metadata.FieldPublished, metadata.FieldDescription} {
		if metadata.TitleField(f) {
			out[f] = true
		}
	}
	return out
}()

// paperLookup is what an online lookup of a paper-only title starts from: the library to search, the stored values with
// their revision, and the query they make.
type paperLookup struct {
	lib      uuid.UUID
	rep      map[string]metadata.Effective
	rev      int64
	query    metadata.Query
	language string
}

// paperLookupFor requires an administrator with access to a library holding a copy, and searches the first such library.
func (a *API) paperLookupFor(ctx context.Context, titleID uuid.UUID) (paperLookup, error) {
	libs, err := a.Reading.PaperOnlyTitle(ctx, titleID)
	if err != nil {
		return paperLookup{}, a.fail(ctx, err)
	}
	p := principal(ctx)
	var out paperLookup
	var denied error = apperr.ErrAccessDenied
	for _, lib := range libs {
		if denied = a.Library.Authorize(ctx, p.UserID, p.IsAdmin, lib); denied == nil {
			out.lib = lib
			break
		}
	}
	if denied != nil {
		return out, a.fail(ctx, denied)
	}
	if out.rep, out.rev, err = a.Metadata.TitleReport(ctx, titleID); err != nil {
		return out, a.fail(ctx, err)
	}
	if out.query.ISBN, out.language, err = a.Reading.PaperLookupHints(ctx, p.UserID, titleID, out.lib); err != nil {
		return out, a.fail(ctx, err)
	}
	if !providerISBN.MatchString(out.query.ISBN) {
		out.query.ISBN = ""
	}
	if f, ok := out.rep[metadata.FieldTitle]; ok && !f.Cleared {
		_ = json.Unmarshal(f.Raw, &out.query.Title)
	}
	if f, ok := out.rep[metadata.FieldAuthors]; ok && !f.Cleared {
		_ = json.Unmarshal(f.Raw, &out.query.Authors)
	}
	return out, nil
}

// registerPaperLookup adds Search online and Auto-fill for paper-only titles (ADR-0162).
func (a *API) registerPaperLookup(api huma.API) {
	huma.Register(api, adminOp(writeOp(op("searchPaperTitleProviders", http.MethodPost, "/admin/titles/{titleId}/metadata/provider-search",
		"Search the library's enabled metadata providers for a book that has only paper copies", "physical-books"))),
		func(ctx context.Context, in *struct {
			TitleIn
			Body wire.ProviderSearch
		}) (*bodyOut[wire.PaperProviderSearchResults], error) {
			id := mustUUID(in.TitleID)
			l, err := a.paperLookupFor(ctx, id)
			if err != nil {
				return nil, err
			}
			q := l.query
			if t := strings.TrimSpace(in.Body.Query.Title); t != "" {
				q.Title = t
			}
			if len(in.Body.Query.Authors) > 0 {
				q.Authors = nil
				for _, x := range in.Body.Query.Authors {
					if x = strings.TrimSpace(x); x != "" {
						q.Authors = append(q.Authors, x)
					}
				}
			}
			if x := strings.ToUpper(strings.TrimSpace(in.Body.Query.ISBN)); x != "" {
				if !providerISBN.MatchString(x) {
					return nil, a.fail(ctx, apperr.Validation("isbn must be 10 or 13 characters with no hyphens."))
				}
				q.ISBN = x
			}
			res, err := a.Enricher.Search(ctx, l.lib, q, metadata.SearchOptions{Fresh: in.Body.Fresh, Only: in.Body.Providers, Prepare: in.Body.Prepare})
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.PaperProviderSearchResults]{Body: wire.PaperProviderSearchResults{
				TitleID: in.TitleID, Enabled: res.Enabled, Providers: res.Providers,
				Query:   wire.ProviderQuery{Title: q.Title, Authors: q.Authors, ISBN: q.ISBN},
				Results: providerResultsWire(res, paperProviderFields)}}, nil
		})

	huma.Register(api, adminOp(writeOp(op("autoFillPaperTitleMetadata", http.MethodPost, "/admin/titles/{titleId}/metadata/auto-fill",
		"Propose values for the empty fields of a book that has only paper copies; nothing is stored", "physical-books"))),
		func(ctx context.Context, in *TitleIn) (*bodyOut[wire.AutoFillResult], error) {
			l, err := a.paperLookupFor(ctx, mustUUID(in.TitleID))
			if err != nil {
				return nil, err
			}
			res, err := a.Enricher.Search(ctx, l.lib, l.query, metadata.SearchOptions{Fresh: true})
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			// A field the person cleared stays empty; only fields with no value at all are offered.
			empty := func(k string) bool {
				f, ok := l.rep[k]
				has := ok && (f.Cleared || (len(f.Raw) > 0 && string(f.Raw) != "null"))
				return paperProviderFields[k] && !has
			}
			fillsSomething := func(m metadata.Match) bool {
				for k := range m.Fields {
					if empty(k) {
						return true
					}
				}
				return false
			}
			m, outcome, rule := metadata.PickAutoFill(res, l.query, l.language, fillsSomething)
			out := wire.AutoFillResult{Outcome: outcome, Filled: []string{}, Rule: rule, Revision: strconv.FormatInt(l.rev, 10)}
			if outcome != "filled" {
				return &bodyOut[wire.AutoFillResult]{Body: out}, nil
			}
			out.Provider, out.Proposed = m.Provider, map[string]wire.MetadataValue{}
			for k, v := range m.Fields {
				if empty(k) {
					out.Proposed[k] = wire.MetadataValue{Raw: v}
				}
			}
			out.Outcome = "proposed"
			if len(out.Proposed) == 0 {
				out.Outcome, out.Proposed = "nothing_to_fill", nil
			} else {
				out.Series = providerSeriesWire(m.Series)
			}
			return &bodyOut[wire.AutoFillResult]{Body: out}, nil
		})
}
