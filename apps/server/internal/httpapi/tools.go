package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// toolLibraries is the libraries a Tools list covers: the one asked for, or every book library the administrator
// manages (ADR-0137).
func (a *API) toolLibraries(ctx context.Context, libraryID string) ([]uuid.UUID, error) {
	if libraryID != "" {
		lib := mustUUID(libraryID)
		if err := a.manage(ctx, lib); err != nil {
			return nil, err
		}
		return []uuid.UUID{lib}, nil
	}
	return a.managedBookLibraries(ctx, false)
}

type toolPage struct {
	LibraryID string `query:"libraryId" format:"uuid" doc:"Only this library."`
	Page      int    `query:"page" minimum:"0" default:"0"`
	Size      int    `query:"size" minimum:"1" maximum:"200" default:"25"`
}

// memberSQL names the book of a file: its ebook edition, or the recording it belongs to.
const memberSQL = `
	LEFT JOIN editions e ON e.file_id = o.file_id
	LEFT JOIN recording_files rf ON rf.file_id = o.file_id
	LEFT JOIN recordings r ON r.id = rf.recording_id AND r.tombstoned_at IS NULL
	LEFT JOIN titles t ON t.id = COALESCE(e.title_id, r.title_id)`

const formatSQL = `COALESCE(e.format, CASE WHEN r.id IS NOT NULL THEN 'audiobook' END, '')`

func (a *API) registerTools(api huma.API) {
	const tag = "tools"

	// ---- missing files ----
	mf := adminOp(readOp(op("listMissingFiles", http.MethodGet, "/admin/tools/missing-files", "Files the scanner no longer finds", tag)))
	mf.Security = secured
	huma.Register(api, mf, func(ctx context.Context, in *toolPage) (*bodyOut[wire.MissingFileList], error) {
		libs, err := a.toolLibraries(ctx, in.LibraryID)
		if err != nil {
			return nil, err
		}
		out := wire.MissingFileList{Items: []wire.MissingFile{}, Page: in.Page, Size: in.Size}
		if len(libs) == 0 {
			return &bodyOut[wire.MissingFileList]{Body: out}, nil
		}
		if err := a.Pool.QueryRow(ctx, `SELECT count(*) FROM file_observations WHERE missing AND library_id = ANY($1)`, libs).Scan(&out.Total); err != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		rows, err := a.Pool.Query(ctx, `SELECT o.file_id, o.library_id, l.name, o.rel_path, o.last_observed_at, o.missing_scans,
				COALESCE(t.id::text, ''), COALESCE(t.title, ''), COALESCE(t.authors, '{}'), `+formatSQL+`, o.size_bytes
			FROM file_observations o JOIN libraries l ON l.id = o.library_id`+memberSQL+`
			WHERE o.missing AND o.library_id = ANY($1)
			ORDER BY l.name, o.rel_path LIMIT $2 OFFSET $3`, libs, in.Size, in.Page*in.Size)
		if err != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		defer rows.Close()
		for rows.Next() {
			var f wire.MissingFile
			var fid, lid uuid.UUID
			var seen time.Time
			var tid, title, format string
			var authors []string
			var size int64
			if err := rows.Scan(&fid, &lid, &f.LibraryName, &f.Path, &seen, &f.MissingScans, &tid, &title, &authors, &format, &size); err != nil {
				return nil, a.fail(ctx, apperr.ErrUnavailable)
			}
			f.FileID, f.LibraryID, f.LastSeenAt = fid.String(), lid.String(), seen.UTC().Format("2006-01-02T15:04:05.000Z")
			if tid != "" {
				f.Book = &wire.ToolMember{TitleID: tid, Title: title, Authors: orEmpty(authors), Format: format, Path: f.Path, LibraryID: f.LibraryID, LibraryName: f.LibraryName, SizeBytes: size}
			}
			out.Items = append(out.Items, f)
		}
		if rows.Err() != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		return &bodyOut[wire.MissingFileList]{Body: out}, nil
	})

	// ---- duplicate books ----
	dup := adminOp(readOp(op("listDuplicates", http.MethodGet, "/admin/tools/duplicates", "Files with identical content, or books with the same title and authors", tag)))
	dup.Security = secured
	huma.Register(api, dup, func(ctx context.Context, in *struct {
		LibraryID string `query:"libraryId" format:"uuid" doc:"Only this library."`
		Page      int    `query:"page" minimum:"0" default:"0"`
		Size      int    `query:"size" minimum:"1" maximum:"200" default:"25"`
		Kind      string `query:"kind" enum:"identical_files,same_title" default:"same_title"`
	}) (*bodyOut[wire.DuplicateGroupList], error) {
		libs, err := a.toolLibraries(ctx, in.LibraryID)
		if err != nil {
			return nil, err
		}
		out := wire.DuplicateGroupList{Items: []wire.DuplicateGroup{}, Page: in.Page, Size: in.Size}
		if len(libs) == 0 {
			return &bodyOut[wire.DuplicateGroupList]{Body: out}, nil
		}
		var keys []string
		var err2 error
		if in.Kind == "identical_files" {
			keys, out.Total, err2 = a.duplicateKeys(ctx, `
				SELECT f.sha256 FROM fingerprints f
				JOIN file_versions v ON v.content_version = f.content_version AND v.current
				JOIN file_observations o ON o.file_id = v.file_id AND NOT o.missing
				WHERE o.library_id = ANY($1)
				GROUP BY f.sha256 HAVING count(DISTINCT v.file_id) > 1`, libs, in.Kind, in.Page, in.Size)
		} else {
			keys, out.Total, err2 = a.duplicateKeys(ctx, "", libs, in.Kind, in.Page, in.Size)
		}
		if err2 != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		for _, k := range keys {
			g := wire.DuplicateGroup{Kind: in.Kind, Key: k, Members: []wire.ToolMember{}}
			var q string
			if in.Kind == "identical_files" {
				q = `SELECT COALESCE(t.id::text, ''), COALESCE(t.title, ''), COALESCE(t.authors, '{}'), ` + formatSQL + `, o.rel_path, o.library_id, l.name, o.size_bytes
					FROM fingerprints f JOIN file_versions v ON v.content_version = f.content_version AND v.current
					JOIN file_observations o ON o.file_id = v.file_id AND NOT o.missing JOIN libraries l ON l.id = o.library_id` + memberSQL + `
					WHERE f.sha256 = $1 AND o.library_id = ANY($2) ORDER BY l.name, o.rel_path`
			} else {
				q = `SELECT t.id::text, t.title, t.authors,
						COALESCE(NULLIF(array_to_string(ARRAY(SELECT DISTINCT e.format FROM editions e WHERE e.title_id = t.id)
							|| CASE WHEN EXISTS (SELECT 1 FROM recordings r WHERE r.title_id = t.id AND r.tombstoned_at IS NULL) THEN ARRAY['audiobook'] ELSE ARRAY[]::text[] END, ', '), ''), ''),
						COALESCE((SELECT o.rel_path FROM editions e JOIN file_observations o ON o.file_id = e.file_id WHERE e.title_id = t.id ORDER BY o.rel_path LIMIT 1),
							(SELECT o.rel_path FROM recordings r JOIN recording_files rf ON rf.recording_id = r.id JOIN file_observations o ON o.file_id = rf.file_id
								WHERE r.title_id = t.id AND r.tombstoned_at IS NULL ORDER BY rf.sequence LIMIT 1), ''),
						l.id, l.name, 0::bigint
					FROM titles t JOIN libraries l ON l.id = (SELECT x.library_id FROM (
						SELECT library_id FROM editions WHERE title_id = t.id UNION SELECT library_id FROM recordings WHERE title_id = t.id) x
						WHERE x.library_id = ANY($2) ORDER BY 1 LIMIT 1)
					WHERE t.id IN (SELECT id FROM (` + strings.ReplaceAll(titleKeySQL, "$1", "$2") + `) s WHERE s.key = $1) ORDER BY t.title, t.created_at`
			}
			rows, err := a.Pool.Query(ctx, q, k, libs)
			if err != nil {
				return nil, a.fail(ctx, apperr.ErrUnavailable)
			}
			for rows.Next() {
				var m wire.ToolMember
				var lid uuid.UUID
				var authors []string
				if err := rows.Scan(&m.TitleID, &m.Title, &authors, &m.Format, &m.Path, &lid, &m.LibraryName, &m.SizeBytes); err != nil {
					rows.Close()
					return nil, a.fail(ctx, apperr.ErrUnavailable)
				}
				m.Authors, m.LibraryID = orEmpty(authors), lid.String()
				g.Members = append(g.Members, m)
			}
			rows.Close()
			out.Items = append(out.Items, g)
		}
		return &bodyOut[wire.DuplicateGroupList]{Body: out}, nil
	})

	// ---- details files (ADR-0138) ----
	df := adminOp(readOp(op("listDetailsFiles", http.MethodGet, "/admin/tools/details-files", "CUE, OPF and Litara JSON files and which book each describes", tag)))
	df.Security = secured
	huma.Register(api, df, func(ctx context.Context, in *struct {
		LibraryID string `query:"libraryId" format:"uuid" doc:"Only this library."`
		Page      int    `query:"page" minimum:"0" default:"0"`
		Size      int    `query:"size" minimum:"1" maximum:"200" default:"25"`
		Status    string `query:"status" enum:"all,in_use,several,matches_none" default:"all"`
	}) (*bodyOut[wire.DetailsFileList], error) {
		libs, err := a.toolLibraries(ctx, in.LibraryID)
		if err != nil {
			return nil, err
		}
		out := wire.DetailsFileList{Items: []wire.DetailsFile{}, Page: in.Page, Size: in.Size}
		if len(libs) == 0 {
			return &bodyOut[wire.DetailsFileList]{Body: out}, nil
		}
		const from = `FROM associations a JOIN libraries l ON l.id = a.library_id
			LEFT JOIN review_items rv ON rv.library_id = a.library_id AND rv.kind = 'association' AND rv.state = 'open' AND rv.candidates->>'sidecar' = a.rel_path
			LEFT JOIN recordings r ON r.id = a.recording_id
			LEFT JOIN editions e ON e.id = a.edition_id
			LEFT JOIN titles t ON t.id = COALESCE(r.title_id, e.title_id)
			CROSS JOIN LATERAL (SELECT CASE
				WHEN a.state = 'associated' THEN 'in_use'
				WHEN COALESCE(CASE WHEN jsonb_typeof(rv.candidates->'recordings') = 'array' THEN jsonb_array_length(rv.candidates->'recordings') ELSE 0 END, 0)
				   + COALESCE(CASE WHEN jsonb_typeof(rv.candidates->'editions') = 'array' THEN jsonb_array_length(rv.candidates->'editions') ELSE 0 END, 0) > 1 THEN 'several'
				ELSE 'matches_none' END AS status) s
			WHERE a.library_id = ANY($1) AND ($2 = 'all' OR s.status = $2)`
		if err := a.Pool.QueryRow(ctx, `SELECT count(*) `+from, libs, in.Status).Scan(&out.Total); err != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		rows, err := a.Pool.Query(ctx, `SELECT a.kind, a.rel_path, a.library_id, l.name, s.status, COALESCE(a.detail, ''),
				COALESCE(t.id::text, ''), COALESCE(t.title, ''), COALESCE(t.authors, '{}'),
				COALESCE(e.format, CASE WHEN r.id IS NOT NULL THEN 'audiobook' END, '') `+from+` ORDER BY l.name, a.rel_path LIMIT $3 OFFSET $4`,
			libs, in.Status, in.Size, in.Page*in.Size)
		if err != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		defer rows.Close()
		for rows.Next() {
			var f wire.DetailsFile
			var lid uuid.UUID
			var tid, title, format string
			var authors []string
			if err := rows.Scan(&f.Kind, &f.Path, &lid, &f.LibraryName, &f.Status, &f.Reason, &tid, &title, &authors, &format); err != nil {
				return nil, a.fail(ctx, apperr.ErrUnavailable)
			}
			f.LibraryID = lid.String()
			if tid != "" {
				f.Book = &wire.ToolMember{TitleID: tid, Title: title, Authors: orEmpty(authors), Format: format, LibraryID: f.LibraryID, LibraryName: f.LibraryName}
			}
			out.Items = append(out.Items, f)
		}
		if rows.Err() != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		return &bodyOut[wire.DetailsFileList]{Body: out}, nil
	})

	// ---- chapter health ----
	ch := adminOp(readOp(op("listChapterHealth", http.MethodGet, "/admin/tools/chapter-health", "Audiobooks sorted by how good their chapters look", tag)))
	ch.Security = secured
	huma.Register(api, ch, func(ctx context.Context, in *struct {
		LibraryID string `query:"libraryId" format:"uuid" doc:"Only this library."`
		Page      int    `query:"page" minimum:"0" default:"0"`
		Size      int    `query:"size" minimum:"1" maximum:"200" default:"25"`
		Kind      string `query:"kind" enum:"none,one_per_file,numbered,edited" default:"none"`
	}) (*bodyOut[wire.ChapterHealthList], error) {
		libs, err := a.toolLibraries(ctx, in.LibraryID)
		if err != nil {
			return nil, err
		}
		out := wire.ChapterHealthList{Items: []wire.ChapterHealthItem{}, Page: in.Page, Size: in.Size}
		if len(libs) == 0 {
			return &bodyOut[wire.ChapterHealthList]{Body: out}, nil
		}
		counts, err := a.Pool.Query(ctx, chapterCTE+`SELECT kind, count(*) FROM cls GROUP BY kind`, libs)
		if err != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		for counts.Next() {
			var k string
			var n int
			if err := counts.Scan(&k, &n); err != nil {
				counts.Close()
				return nil, a.fail(ctx, apperr.ErrUnavailable)
			}
			switch k {
			case "none":
				out.Counts.None = n
			case "one_per_file":
				out.Counts.OnePerFile = n
			case "numbered":
				out.Counts.Numbered = n
			case "edited":
				out.Counts.Edited = n
			}
		}
		counts.Close()
		out.Total = map[string]int{"none": out.Counts.None, "one_per_file": out.Counts.OnePerFile, "numbered": out.Counts.Numbered, "edited": out.Counts.Edited}[in.Kind]
		rows, err := a.Pool.Query(ctx, chapterCTE+`SELECT c.id, t.id, t.title, t.authors, c.library_id, l.name, c.files, c.n, COALESCE(c.source, '')
			FROM cls c JOIN titles t ON t.id = c.title_id JOIN libraries l ON l.id = c.library_id
			WHERE c.kind = $2 ORDER BY t.title, c.id LIMIT $3 OFFSET $4`, libs, in.Kind, in.Size, in.Page*in.Size)
		if err != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		defer rows.Close()
		for rows.Next() {
			var it wire.ChapterHealthItem
			var rid, tid, lid uuid.UUID
			var authors []string
			if err := rows.Scan(&rid, &tid, &it.Title, &authors, &lid, &it.LibraryName, &it.Files, &it.Chapters, &it.Source); err != nil {
				return nil, a.fail(ctx, apperr.ErrUnavailable)
			}
			it.RecordingID, it.TitleID, it.LibraryID, it.Authors = rid.String(), tid.String(), lid.String(), orEmpty(authors)
			out.Items = append(out.Items, it)
		}
		if rows.Err() != nil {
			return nil, a.fail(ctx, apperr.ErrUnavailable)
		}
		return &bodyOut[wire.ChapterHealthList]{Body: out}, nil
	})
}

// titleKeySQL groups titles that hold files in the given libraries by normalised title and authors.
const titleKeySQL = `SELECT lower(btrim(t.title)) || ' | ' || array_to_string(ARRAY(SELECT lower(btrim(x)) FROM unnest(t.authors) x ORDER BY 1), ', ') AS key, t.id
	FROM titles t WHERE EXISTS (SELECT 1 FROM editions e WHERE e.title_id = t.id AND e.library_id = ANY($1))
		OR EXISTS (SELECT 1 FROM recordings r WHERE r.title_id = t.id AND r.tombstoned_at IS NULL AND r.library_id = ANY($1))`

// duplicateKeys pages the group keys of a duplicate query and counts them all.
func (a *API) duplicateKeys(ctx context.Context, grouped string, libs []uuid.UUID, kind string, page, size int) ([]string, int, error) {
	q := grouped
	if kind != "identical_files" {
		q = `SELECT key FROM (` + titleKeySQL + `) s GROUP BY key HAVING count(*) > 1`
	}
	var total int
	if err := a.Pool.QueryRow(ctx, `SELECT count(*) FROM (`+q+`) g`, libs).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := a.Pool.Query(ctx, `SELECT * FROM (`+q+`) g ORDER BY 1 LIMIT $2 OFFSET $3`, libs, size, page*size)
	if err != nil {
		return nil, 0, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return keys, total, err
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// chapterCTE classifies every current recording in the libraries ($1) as edited, numbered, one_per_file or none, in
// that order of precedence (ADR-0137).
const chapterCTE = `WITH base AS (
	SELECT r.id, r.title_id, r.library_id,
		(SELECT count(*) FROM recording_files rf WHERE rf.recording_id = r.id)::int AS files,
		(SELECT s.source FROM chapter_sources s WHERE s.recording_id = r.id ORDER BY CASE s.source WHEN 'user' THEN 0 WHEN 'cue' THEN 1 ELSE 2 END LIMIT 1) AS source,
		(SELECT s.starts FROM chapter_sources s WHERE s.recording_id = r.id ORDER BY CASE s.source WHEN 'user' THEN 0 WHEN 'cue' THEN 1 ELSE 2 END LIMIT 1) AS starts
	FROM recordings r WHERE r.tombstoned_at IS NULL AND r.library_id = ANY($1)
), cnt AS (
	SELECT b.*, COALESCE(jsonb_array_length(b.starts), 0) AS n FROM base b
), cls AS (
	SELECT c.*, CASE
		WHEN c.source = 'user' THEN 'edited'
		WHEN c.n > 1 AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(c.starts) e WHERE COALESCE(e->>'label', '') !~* '^(track|chapter|part|disc|cd)?[ _.-]*[0-9]+$') THEN 'numbered'
		WHEN c.files > 1 AND c.n <= c.files THEN 'one_per_file'
		WHEN c.files <= 1 AND c.n <= 1 THEN 'none'
		ELSE 'ok' END AS kind
	FROM cnt c
)
`
