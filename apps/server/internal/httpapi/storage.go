package httpapi

import (
	"context"
	"net/http"
	"os"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/bookdrop"
	"github.com/deranjer/ebooker/apps/server/internal/storage"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// storageReport checks every folder the server writes to (ADR-0166): the cache, the temporary folder, the book drop
// when it is set, and the root of each managed or podcast library.
func (a *API) storageReport(ctx context.Context) (wire.StorageReport, error) {
	out := wire.StorageReport{Checks: []wire.StorageCheck{}}
	add := func(c wire.StorageCheck) {
		if c.State != storage.StateOK {
			out.Problems++
		}
		out.Checks = append(out.Checks, c)
	}

	cache := wire.StorageCheck{Kind: "cache", Label: "Cache", Path: a.Cache.Dir, State: a.Cache.State, Message: a.Cache.Message}
	if cache.State == "" {
		cache.State, cache.Message = storage.StateUnavailable, "No cache folder is set up, so web reader copies of EPUB and FB2 books and comic pages are unavailable. Set LITARA_CACHE_DIR to a writable folder."
	}
	if a.Cache.Dir != "" {
		if st, msg := storage.Probe(a.Cache.Dir, true); st != storage.StateOK {
			cache.State, cache.Message = st, msg+" Web reader copies of EPUB and FB2 books and comic pages fail until it is fixed."
		}
	}
	add(cache)

	tmp := os.TempDir()
	st, msg := storage.Probe(tmp, false)
	if st != storage.StateOK {
		msg += " Uploads to the book drop fail. Set TMPDIR to a writable folder (the shipped compose file uses /cache/tmp)."
	} else {
		msg = "Uploads are read here before they enter the book drop."
	}
	add(wire.StorageCheck{Kind: "temp", Label: "Temporary folder", Path: tmp, State: st, Message: msg})

	var libs []struct {
		id         uuid.UUID
		name, root string
	}
	if a.Pool != nil {
		rows, err := a.Pool.Query(ctx, `SELECT l.id, l.name, c.root_path FROM libraries l JOIN library_config c ON c.library_id = l.id
			WHERE c.mode = 'managed' OR l.content = 'podcasts' ORDER BY l.name`)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var l struct {
				id         uuid.UUID
				name, root string
			}
			if err := rows.Scan(&l.id, &l.name, &l.root); err != nil {
				rows.Close()
				return out, err
			}
			libs = append(libs, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return out, err
		}
	}

	if a.BookDrop != nil && a.BookDrop.Enabled() {
		roots := make([]string, 0, len(libs))
		for _, l := range libs {
			roots = append(roots, l.root)
		}
		h := a.BookDrop.Check(roots)
		state := storage.StateOK
		switch h.State {
		case bookdrop.FolderOK:
		case bookdrop.FolderMissing, bookdrop.FolderNotFolder:
			state = storage.StateMissing
		case bookdrop.FolderNotWritable:
			state = storage.StateNotWritable
		default:
			state = ""
		}
		if state != "" {
			add(wire.StorageCheck{Kind: "book_drop", Label: "Book drop", Path: h.Path, State: state, Message: h.Message})
		}
	}

	for _, l := range libs {
		id := l.id
		st, msg := storage.Probe(l.root, false)
		if st == storage.StateOK {
			msg = "Imports and downloads can be written here."
		} else {
			msg += " Imports, podcast downloads and file changes in this library fail."
		}
		add(wire.StorageCheck{Kind: "library", Label: l.name, Path: l.root, State: st, Message: msg, LibraryID: &id})
	}
	return out, nil
}

func (a *API) registerStorage(api huma.API) {
	o := adminOp(op("getStorageReport", http.MethodGet, "/admin/storage",
		"Whether the server can write to each folder it writes to", "admin"))
	o.Security = secured
	huma.Register(api, o, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.StorageReport], error) {
		v, err := a.storageReport(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.StorageReport]{Body: v}, nil
	})
}
