package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// tools is every MCP tool. Each wraps /api/v1 operations, so Litara's own authorization applies on top of the
// capability check: an upkeep tool called for a person without admin, or for a library they have no grant on, is
// refused exactly as the web app would be.
var tools = []registeredTool{
	tool(toolDef{Name: "whoami", ReadOnly: true,
		Description: "Who this connection acts for, the capabilities it may use now, and the capabilities it lacks."}, whoami),

	tool(toolDef{Name: "list_libraries", Capability: "library:read", ReadOnly: true,
		Description: "List the libraries the person can see, with their ids, content kind and title counts."}, listLibraries),
	tool(toolDef{Name: "search_titles", Capability: "library:read", ReadOnly: true,
		Description: "Search titles by text, author, series or kind, optionally in one library. Returns compact rows; use get_title for details."}, searchTitles),
	tool(toolDef{Name: "get_title", Capability: "library:read", ReadOnly: true,
		Description: "Get one title in full: authors, series, editions and recordings, and metadata."}, getTitle),
	tool(toolDef{Name: "library_stats", Capability: "library:read", ReadOnly: true,
		Description: "Counts across the person's libraries: titles, formats, genres, authors, decades."}, libraryStats),

	tool(toolDef{Name: "list_attention", Capability: "upkeep:read", ReadOnly: true,
		Description: "List Needs attention: questions the file scanner could not settle by itself (same book, moved files, audio order, mixed albums and so on), with the books and files involved."}, listAttention),
	tool(toolDef{Name: "upkeep_report", Capability: "upkeep:read", ReadOnly: true,
		Description: "Read an Upkeep report: duplicates, missing_files or chapter_health, optionally for one library."}, upkeepReport),
	tool(toolDef{Name: "list_scans", Capability: "upkeep:read", ReadOnly: true,
		Description: "List recent library scans (for one library) and metadata scans, with their state, so you can tell whether one is already running."}, listScans),

	tool(toolDef{Name: "recommend_attention", Capability: "upkeep:recommend", Idempotent: true,
		Description: "Suggest an answer for a Needs attention item, with your reasoning. Nothing changes until an administrator applies it in Upkeep. A newer suggestion replaces yours. The resolution uses the same fields as resolve_attention."}, recommendAttention),
	tool(toolDef{Name: "resolve_attention", Capability: "upkeep:resolve", Destructive: true,
		Description: "Answer a Needs attention item directly, as an administrator would in Upkeep. Prefer recommend_attention unless the person asked you to resolve items yourself. Actions by situation: same_book link (titleId) or keep_separate; moved_file move (missingFileId, newPath); audio_order order (files in order); mixed_albums group_as_one or separate; chapter_lists choose (path); sidecar_owner/sidecar_unowned assign (recordingId or editionId); any item ignore."}, resolveAttention),
	tool(toolDef{Name: "start_library_scan", Capability: "upkeep:scan",
		Description: "Start a file scan of one library (verify also re-hashes every file, which is slow). Check list_scans first so you do not start one that is already running."}, startLibraryScan),
	tool(toolDef{Name: "start_metadata_scan", Capability: "upkeep:scan",
		Description: "Start a full online metadata scan, of one library or of every library allowed online lookup."}, startMetadataScan),
	tool(toolDef{Name: "cancel_metadata_scan", Capability: "upkeep:scan", Idempotent: true,
		Description: "Stop a running metadata scan (scanId from list_scans)."}, cancelMetadataScan),
	tool(toolDef{Name: "refresh_podcast", Capability: "upkeep:scan", Idempotent: true,
		Description: "Fetch a podcast's feed now for new episodes."}, refreshPodcast),

	tool(toolDef{Name: "list_shelves", Capability: "reading:read", ReadOnly: true,
		Description: "List the person's shelves, or the titles on one shelf when shelfId is given."}, listShelves),
	tool(toolDef{Name: "currently_reading", Capability: "reading:read", ReadOnly: true,
		Description: "Titles the person is reading now."}, currentlyReading),
	tool(toolDef{Name: "reading_stats", Capability: "reading:read", ReadOnly: true,
		Description: "The person's reading statistics for a date range (default: this year so far) and their goal for the year."}, readingStats),
	tool(toolDef{Name: "save_shelf", Capability: "reading:write",
		Description: "Create a manual shelf (leave shelfId out) or change one of the person's own: rename it, share or hide it, add or remove titles."}, saveShelf),
	tool(toolDef{Name: "set_title_personal", Capability: "reading:write", Idempotent: true,
		Description: "Set the person's private rating, review, started and finished dates, or reading status (such as want_to_read or abandoned) on a title. Fields left out keep their value. Reading positions are never changed."}, setTitlePersonal),
}

type noArgs struct{}

type pageArgs struct {
	Page int `json:"page,omitempty" jsonschema:"page number from 0"`
	Size int `json:"size,omitempty" jsonschema:"items per page, at most 50"`
}

func (p pageArgs) set(q url.Values, defSize, maxSize int) {
	size := p.Size
	if size <= 0 {
		size = defSize
	}
	q.Set("size", strconv.Itoa(min(size, maxSize)))
	if p.Page > 0 {
		q.Set("page", strconv.Itoa(p.Page))
	}
}

func whoami(ctx context.Context, c *call, _ noArgs) (any, error) {
	var me json.RawMessage
	if err := c.get(ctx, "/me", nil, &me); err != nil {
		return nil, err
	}
	p, err := c.s.Policy(ctx)
	if err != nil {
		return nil, err
	}
	missing := []string{}
	for _, cp := range Capabilities {
		if !c.id.Can(cp.Name) && p.Allows(cp.Name, c.id.IsAdmin) {
			missing = append(missing, cp.Name)
		}
	}
	return map[string]any{"user": me, "app": c.id.ClientName, "capabilities": c.id.Capabilities,
		"couldAlsoBeGranted": missing, "administrator": c.id.IsAdmin}, nil
}

func listLibraries(ctx context.Context, c *call, _ noArgs) (any, error) {
	var out json.RawMessage
	err := c.get(ctx, "/libraries", url.Values{"size": {"200"}}, &out)
	return out, err
}

type searchArgs struct {
	Q         string `json:"q,omitempty" jsonschema:"text to find in title, authors and series"`
	LibraryID string `json:"libraryId,omitempty" jsonschema:"only this library (uuid)"`
	Author    string `json:"author,omitempty" jsonschema:"part of an author name"`
	Series    string `json:"series,omitempty" jsonschema:"part of a series name"`
	MediaKind string `json:"mediaKind,omitempty" jsonschema:"ebook or audio"`
	Status    string `json:"status,omitempty" jsonschema:"the person's reading state: unread, reading or finished"`
	Sort      string `json:"sort,omitempty" jsonschema:"title, author, series, published, added or rating (default title)"`
	pageArgs
}

func searchTitles(ctx context.Context, c *call, a searchArgs) (any, error) {
	q := url.Values{}
	for k, v := range map[string]string{"q": a.Q, "libraryId": a.LibraryID, "author": a.Author, "series": a.Series,
		"mediaKind": a.MediaKind, "status": a.Status, "sort": a.Sort} {
		if v != "" {
			q.Set(k, v)
		}
	}
	a.set(q, 20, 50)
	var out json.RawMessage
	err := c.get(ctx, "/titles", q, &out)
	return out, err
}

type titleArgs struct {
	TitleID string `json:"titleId" jsonschema:"the title's id (uuid)"`
}

func getTitle(ctx context.Context, c *call, a titleArgs) (any, error) {
	var out json.RawMessage
	err := c.get(ctx, "/titles/"+url.PathEscape(a.TitleID), nil, &out)
	return out, err
}

func libraryStats(ctx context.Context, c *call, _ noArgs) (any, error) {
	var out json.RawMessage
	err := c.get(ctx, "/stats/library", nil, &out)
	return out, err
}

type libraryPageArgs struct {
	LibraryID string `json:"libraryId,omitempty" jsonschema:"only this library (uuid)"`
	pageArgs
}

func listAttention(ctx context.Context, c *call, a libraryPageArgs) (any, error) {
	q := url.Values{}
	if a.LibraryID != "" {
		q.Set("libraryId", a.LibraryID)
	}
	a.set(q, 20, 50)
	var out json.RawMessage
	err := c.get(ctx, "/admin/attention", q, &out)
	return out, err
}

type reportArgs struct {
	Report string `json:"report" jsonschema:"duplicates, missing_files or chapter_health"`
	Kind   string `json:"kind,omitempty" jsonschema:"for duplicates: same_title (default) or identical_files; for chapter_health: none (default), one_per_file, numbered or edited"`
	libraryPageArgs
}

func upkeepReport(ctx context.Context, c *call, a reportArgs) (any, error) {
	path := map[string]string{"duplicates": "/admin/tools/duplicates", "missing_files": "/admin/tools/missing-files",
		"chapter_health": "/admin/tools/chapter-health"}[a.Report]
	if path == "" {
		return nil, fmt.Errorf("report must be duplicates, missing_files or chapter_health")
	}
	q := url.Values{}
	if a.LibraryID != "" {
		q.Set("libraryId", a.LibraryID)
	}
	if a.Kind != "" && a.Report != "missing_files" {
		q.Set("kind", a.Kind)
	}
	a.set(q, 25, 50)
	var out json.RawMessage
	err := c.get(ctx, path, q, &out)
	return out, err
}

type scansArgs struct {
	LibraryID string `json:"libraryId,omitempty" jsonschema:"also list this library's file scans (uuid)"`
}

func listScans(ctx context.Context, c *call, a scansArgs) (any, error) {
	out := map[string]any{}
	var meta json.RawMessage
	if err := c.get(ctx, "/admin/metadata/scans", nil, &meta); err != nil {
		return nil, err
	}
	out["metadataScans"] = meta
	if a.LibraryID != "" {
		var files json.RawMessage
		if err := c.get(ctx, "/admin/libraries/"+url.PathEscape(a.LibraryID)+"/scans", url.Values{"size": {"10"}}, &files); err != nil {
			return nil, err
		}
		out["libraryScans"] = files
	}
	return out, nil
}

type shelvesArgs struct {
	ShelfID string `json:"shelfId,omitempty" jsonschema:"list this shelf's titles instead (uuid)"`
	pageArgs
}

func listShelves(ctx context.Context, c *call, a shelvesArgs) (any, error) {
	var out json.RawMessage
	if a.ShelfID != "" {
		q := url.Values{}
		a.set(q, 25, 50)
		err := c.get(ctx, "/shelves/"+url.PathEscape(a.ShelfID)+"/titles", q, &out)
		return out, err
	}
	err := c.get(ctx, "/shelves", url.Values{"scope": {"mine"}}, &out)
	return out, err
}

func currentlyReading(ctx context.Context, c *call, a pageArgs) (any, error) {
	q := url.Values{"status": {"reading"}}
	a.set(q, 20, 50)
	var out json.RawMessage
	err := c.get(ctx, "/titles", q, &out)
	return out, err
}

type statsArgs struct {
	From     string `json:"from,omitempty" jsonschema:"first date, YYYY-MM-DD (default: 1 January this year)"`
	To       string `json:"to,omitempty" jsonschema:"last date, YYYY-MM-DD, at most 366 days after from (default: today)"`
	TimeZone string `json:"timeZone,omitempty" jsonschema:"IANA time zone that defines the days, such as Europe/Berlin (default UTC)"`
}

func readingStats(ctx context.Context, c *call, a statsArgs) (any, error) {
	tz := a.TimeZone
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("unknown time zone %q", tz)
	}
	today := c.s.now().In(loc)
	if a.To == "" {
		a.To = today.Format(time.DateOnly)
	}
	if a.From == "" {
		a.From = time.Date(today.Year(), 1, 1, 0, 0, 0, 0, loc).Format(time.DateOnly)
	}
	var stats, goal json.RawMessage
	if err := c.get(ctx, "/stats/reading", url.Values{"from": {a.From}, "to": {a.To}, "timeZone": {tz}}, &stats); err != nil {
		return nil, err
	}
	out := map[string]any{"stats": stats}
	if err := c.get(ctx, "/reading-goals/"+strconv.Itoa(today.Year()), url.Values{"timeZone": {tz}}, &goal); err == nil {
		out["goal"] = goal
	}
	return out, nil
}
