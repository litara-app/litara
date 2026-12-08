package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/importer"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// bookDropMaxBytes bounds one upload request. Files are spooled to the server's temporary folder while it is read.
const bookDropMaxBytes = 8 << 30

// registerBookDrop mounts the book drop (ADR-0140). The folder is the server's, so its listing, uploads and deletes
// need an administrator; a plan from it also needs management of the target library, as every import does.
func (a *API) registerBookDrop(api huma.API) {
	huma.Register(api, adminOp(op("getBookDrop", http.MethodGet, "/admin/book-drop", "List the files in the book drop folder", "ingest")),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.BookDrop], error) {
			out := wire.BookDrop{Enabled: a.BookDrop.Enabled(), Files: []wire.BookDropFile{}}
			if !out.Enabled {
				return &bodyOut[wire.BookDrop]{Body: out}, nil
			}
			files, err := a.BookDrop.List(ctx)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			for _, f := range files {
				out.Files = append(out.Files, wire.BookDropFile{Path: f.Rel, SizeBytes: f.Size, ModifiedAt: f.Modified.UTC().Format(time.RFC3339Nano), Ready: f.Ready})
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
		if !a.BookDrop.Enabled() {
			return nil, a.fail(ctx, apperr.New(http.StatusNotFound, "book_drop_off", "No book drop folder is set up on this server (LITARA_BOOK_DROP_PATH)."))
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
