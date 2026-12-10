package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/importer"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// bookDropMaxBytes bounds one upload request. Files are spooled to the server's temporary folder while it is read.
const bookDropMaxBytes = 8 << 30

var errBookDropOff = apperr.New(http.StatusNotFound, "book_drop_off", "The book drop is turned off. An administrator can turn it on in Setup > Book drop.")

// bookDropSwitch reads the administrator's switch (ADR-0157). A database without the row reads as off.
func (a *API) bookDropSwitch(ctx context.Context) (bool, error) {
	st, err := sqlcgen.New(a.Pool).GetBookDropSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return st.Enabled, err
}

// bookDropOn reports whether the book drop works: a folder is configured and the switch is on.
func (a *API) bookDropOn(ctx context.Context) (bool, error) {
	if !a.BookDrop.Enabled() {
		return false, nil
	}
	return a.bookDropSwitch(ctx)
}

func (a *API) requireBookDrop(ctx context.Context) error {
	on, err := a.bookDropOn(ctx)
	if err != nil {
		return err
	}
	if !on {
		return errBookDropOff
	}
	return nil
}

func (a *API) bookDropSettings(ctx context.Context) (wire.BookDropSettings, error) {
	on, err := a.bookDropSwitch(ctx)
	if err != nil {
		return wire.BookDropSettings{}, err
	}
	rows, err := sqlcgen.New(a.Pool).ListLibraryRoots(ctx)
	if err != nil {
		return wire.BookDropSettings{}, err
	}
	roots := make([]string, 0, len(rows))
	for _, r := range rows {
		roots = append(roots, r.RootPath)
	}
	h := a.BookDrop.Check(roots)
	return wire.BookDropSettings{Enabled: on, Path: h.Path, Folder: h.State, Message: h.Message}, nil
}

// registerBookDrop mounts the book drop (ADR-0140). The folder is the server's, so its listing, uploads and deletes
// need an administrator; a plan from it also needs management of the target library, as every import does.
func (a *API) registerBookDrop(api huma.API) {
	gs := adminOp(op("getBookDropSettings", http.MethodGet, "/admin/book-drop-settings", "The book drop switch and the state of its folder", "ingest"))
	gs.Security = secured
	huma.Register(api, gs, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.BookDropSettings], error) {
		v, err := a.bookDropSettings(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.BookDropSettings]{Body: v}, nil
	})

	ps := adminOp(writeOp(op("setBookDropSettings", http.MethodPut, "/admin/book-drop-settings", "Turn the book drop on or off", "ingest")))
	ps.Security = secured
	huma.Register(api, ps, func(ctx context.Context, in *struct{ Body wire.BookDropSettingsWrite }) (*bodyOut[wire.BookDropSettings], error) {
		if in.Body.Enabled && !a.BookDrop.Enabled() {
			return nil, a.fail(ctx, apperr.New(http.StatusConflict, "book_drop_path_required",
				"Set LITARA_BOOK_DROP_PATH to a folder the server can write to, and restart Litara, before turning on the book drop."))
		}
		by := uuid.NullUUID{UUID: principal(ctx).UserID, Valid: true}
		if err := sqlcgen.New(a.Pool).SetBookDropEnabled(ctx, sqlcgen.SetBookDropEnabledParams{Enabled: in.Body.Enabled, UpdatedBy: by}); err != nil {
			return nil, a.fail(ctx, err)
		}
		v, err := a.bookDropSettings(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.BookDropSettings]{Body: v}, nil
	})

	huma.Register(api, adminOp(op("getBookDrop", http.MethodGet, "/admin/book-drop", "List the files in the book drop folder", "ingest")),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.BookDrop], error) {
			on, err := a.bookDropOn(ctx)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			out := wire.BookDrop{Enabled: on, Files: []wire.BookDropFile{}}
			if !out.Enabled {
				return &bodyOut[wire.BookDrop]{Body: out}, nil
			}
			files, err := a.BookDrop.List(ctx)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			entries, order, err := a.dropEntries(ctx, files)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			for _, f := range files {
				bf := wire.BookDropFile{Path: f.Rel, SizeBytes: f.Size, ModifiedAt: f.Modified.UTC().Format(time.RFC3339Nano), Ready: f.Ready}
				if e, ok := entries[f.Rel]; ok {
					bf.Search, bf.Match = dropSearchWire(e.Terms), dropMatchWire(e, order)
				}
				out.Files = append(out.Files, bf)
			}
			return &bodyOut[wire.BookDrop]{Body: out}, nil
		})

	up := adminOp(writeOp(op("uploadToBookDrop", http.MethodPost, "/admin/book-drop/files",
		"Upload books into the book drop folder. Nothing is imported until a plan is approved.", "ingest")))
	up.DefaultStatus, up.MaxBodyBytes, up.BodyReadTimeout = http.StatusCreated, bookDropMaxBytes, -1
	huma.Register(api, up, func(ctx context.Context, in *struct {
		RawBody huma.MultipartFormFiles[struct {
			Files []huma.FormFile `form:"files" contentType:"application/octet-stream" required:"true"`
		}]
	}) (*bodyOut[wire.BookDropUploaded], error) {
		if in.RawBody.Form != nil {
			defer func() { _ = in.RawBody.Form.RemoveAll() }()
		}
		if err := a.requireBookDrop(ctx); err != nil {
			return nil, a.fail(ctx, err)
		}
		out := wire.BookDropUploaded{Paths: []string{}}
		for _, f := range in.RawBody.Data().Files {
			rel, err := a.BookDrop.Upload(ctx, f.Filename, f.File)
			_ = f.Close()
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			out.Paths = append(out.Paths, rel)
		}
		return &bodyOut[wire.BookDropUploaded]{Body: out}, nil
	})

	del := adminOp(writeOp(op("deleteBookDropFile", http.MethodDelete, "/admin/book-drop/files",
		"Delete one file from the book drop folder (it is not in any library)", "ingest")))
	del.DefaultStatus = http.StatusNoContent
	huma.Register(api, del, func(ctx context.Context, in *struct {
		Path string `query:"path" required:"true" minLength:"1" maxLength:"4096"`
	}) (*noContent, error) {
		if err := a.requireBookDrop(ctx); err != nil {
			return nil, a.fail(ctx, err)
		}
		return nil, a.fail2(ctx, a.BookDrop.Delete(ctx, in.Path))
	})

	pl := adminOp(op("planBookDropImport", http.MethodPost, "/admin/libraries/{libraryId}/book-drop-imports",
		"Plan an import of book drop files for review (nothing is copied or removed)", "ingest"))
	pl.Security, pl.DefaultStatus = secured, http.StatusCreated
	huma.Register(api, pl, func(ctx context.Context, in *struct {
		LibraryID string `path:"libraryId" format:"uuid"`
		Body      wire.PlanBookDropImport
	}) (*bodyOut[wire.ImportPlan], error) {
		lib := mustUUID(in.LibraryID)
		if err := a.manage(ctx, lib); err != nil {
			return nil, err
		}
		if err := a.requireBookDrop(ctx); err != nil {
			return nil, a.fail(ctx, err)
		}
		if err := a.BookDrop.Ready(ctx, in.Body.Files); err != nil {
			return nil, a.fail(ctx, err)
		}
		root, err := a.BookDrop.Path()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		p, items, err := a.Importer.PlanFiles(ctx, lib, root, in.Body.Files, importer.OriginDrop, principal(ctx).UserID)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.ImportPlan]{Body: toImportPlan(p, items)}, nil
	})
}
