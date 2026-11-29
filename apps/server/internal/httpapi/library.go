package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/library"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

type libraryPath struct {
	LibraryID string `path:"libraryId" format:"uuid"`
}

// registerLibraries mounts the T004 library-management routes (contracts/t004).
// Every route needs an administrator AND an explicit grant on the library
// (ADR-0056); creating a library grants nobody access.
func (a *API) registerLibraries(api huma.API) {
	// Any administrator may browse: it is what choosing the folder of a new library needs, before there is a grant.
	bf := adminOp(op("browseFolders", http.MethodGet, "/admin/folders", "List folders inside the server's media folder", "libraries"))
	huma.Register(api, bf, func(ctx context.Context, in *struct {
		Path string `query:"path" maxLength:"4096" doc:"A folder returned by this operation; empty for the starting point"`
	}) (*bodyOut[wire.FolderList], error) {
		out, err := library.Browse(a.Config.MediaRoots(), in.Path)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.FolderList]{Body: out}, nil
	})

	wt := adminOp(op("testFolderWrite", http.MethodPost, "/admin/folders/write-test", "Check that the server can write in a folder", "libraries"))
	wt.Security = secured
	huma.Register(api, wt, func(ctx context.Context, in *struct{ Body wire.WriteTestRequest }) (*bodyOut[wire.WriteTest], error) {
		out, err := library.TestWrite(a.Config.MediaRoots(), in.Body.Path)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.WriteTest]{Body: out}, nil
	})

	cl := adminOp(op("createLibrary", http.MethodPost, "/admin/libraries", "Create a library with its ingestion configuration", "libraries"))
	cl.Security, cl.DefaultStatus = secured, http.StatusCreated
	huma.Register(api, cl, func(ctx context.Context, in *struct{ Body wire.CreateLibrary }) (*bodyOut[wire.LibraryDetail], error) {
		d, err := a.Library.Create(ctx, in.Body)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.LibraryDetail]{Body: d}, nil
	})

	gl := adminOp(op("getLibraryAdmin", http.MethodGet, "/admin/libraries/{libraryId}", "Read library configuration and root health", "libraries"))
	huma.Register(api, gl, func(ctx context.Context, in *libraryPath) (*bodyOut[wire.LibraryDetail], error) {
		id := mustUUID(in.LibraryID)
		p := principal(ctx)
		if err := a.Library.Authorize(ctx, p.UserID, p.IsAdmin, id); err != nil {
			return nil, a.fail(ctx, err)
		}
		d, err := a.Library.Get(ctx, id)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.LibraryDetail]{Body: d}, nil
	})

	pl := adminOp(op("putLibraryConfig", http.MethodPut, "/admin/libraries/{libraryId}/config", "Replace library configuration", "libraries"))
	pl.Security = secured
	huma.Register(api, pl, func(ctx context.Context, in *struct {
		LibraryID string `path:"libraryId" format:"uuid"`
		Body      wire.LibraryConfig
	}) (*bodyOut[wire.LibraryDetail], error) {
		id := mustUUID(in.LibraryID)
		p := principal(ctx)
		if err := a.Library.Authorize(ctx, p.UserID, p.IsAdmin, id); err != nil {
			return nil, a.fail(ctx, err)
		}
		d, err := a.Library.Put(ctx, id, in.Body)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.LibraryDetail]{Body: d}, nil
	})

	pi := adminOp(op("putLibraryIcon", http.MethodPut, "/admin/libraries/{libraryId}/icon", "Choose the icon shown for a library", "libraries"))
	pi.Security = secured
	huma.Register(api, pi, func(ctx context.Context, in *struct {
		LibraryID string `path:"libraryId" format:"uuid"`
		Body      wire.LibraryIcon
	}) (*bodyOut[wire.Library], error) {
		id := mustUUID(in.LibraryID)
		p := principal(ctx)
		if err := a.Library.Authorize(ctx, p.UserID, p.IsAdmin, id); err != nil {
			return nil, a.fail(ctx, err)
		}
		out, err := a.Library.SetIcon(ctx, id, in.Body.Icon)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.Library]{Body: out}, nil
	})
}
