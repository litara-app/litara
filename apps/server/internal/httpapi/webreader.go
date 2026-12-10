package httpapi

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/ingest"
	"github.com/deranjer/ebooker/apps/server/internal/media"
	"github.com/deranjer/ebooker/apps/server/internal/readercopy"
	"github.com/deranjer/ebooker/apps/server/internal/storage"
	"github.com/deranjer/ebooker/apps/server/internal/webreader"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// errWebReaderOff answers reader requests while the web reader is turned off (ADR-0131).
var errWebReaderOff = apperr.New(http.StatusNotFound, "web_reader_off", "The web reader is turned off on this server. The book can still be downloaded.")

// errNoReaderCache answers reader copies when no cache folder could be written at start (ADR-0166).
var errNoReaderCache = apperr.New(http.StatusServiceUnavailable, "temporarily_unavailable",
	"The web reader has no cache folder it can write to, so EPUB and FB2 books cannot be opened here. "+
		"An administrator sees why at the top of Setup; set LITARA_CACHE_DIR to a writable folder. The book can still be downloaded.")

// cacheWriteFailed answers a reader copy that could not be made: when the cache folder refused it, it says why.
func cacheWriteFailed(err error) error {
	var pe *fs.PathError
	var le *os.LinkError
	if errors.As(err, &pe) || errors.As(err, &le) {
		return apperr.New(http.StatusServiceUnavailable, "temporarily_unavailable",
			"The web reader could not save its copy of this book in the cache folder. "+storage.Why(err)+" The book can still be downloaded.")
	}
	return apperr.New(http.StatusServiceUnavailable, "temporarily_unavailable",
		"The web reader could not make its copy of this book; the server log has the cause. The book can still be downloaded.")
}

func settingsOut(s webreader.Settings) wire.WebReaderSettings {
	return wire.WebReaderSettings{Enabled: s.Enabled, LockedByServer: s.LockedOff, Effective: s.Effective}
}

// registerWebReader mounts the web reader switch and the reader copies (ADR-0131).
func (a *API) registerWebReader(api huma.API) {
	const tag = "reading"
	svc := func() (*webreader.Service, error) {
		if a.WebReader == nil {
			return nil, apperr.ErrUnavailable
		}
		return a.WebReader, nil
	}

	huma.Register(api, readOp(op("getWebReader", http.MethodGet, "/web-reader", "Whether books can be read in the browser", tag)),
		func(ctx context.Context, _ *struct{}) (*bodyOut[wire.WebReader], error) {
			return &bodyOut[wire.WebReader]{Body: wire.WebReader{Enabled: a.WebReader.Enabled(ctx)}}, nil
		})

	gs := adminOp(readOp(op("getWebReaderSettings", http.MethodGet, "/admin/web-reader-settings", "The web reader switch and whether the server locks it off", tag)))
	gs.Security = secured
	huma.Register(api, gs, func(ctx context.Context, _ *struct{}) (*bodyOut[wire.WebReaderSettings], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		v, err := s.Settings(ctx)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.WebReaderSettings]{Body: settingsOut(v)}, nil
	})
	ps := adminOp(writeOp(op("setWebReaderSettings", http.MethodPut, "/admin/web-reader-settings", "Turn the web reader on or off", tag)))
	ps.Security = secured
	huma.Register(api, ps, func(ctx context.Context, in *struct{ Body wire.WebReaderSettingsChange }) (*bodyOut[wire.WebReaderSettings], error) {
		s, err := svc()
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		v, err := s.Set(ctx, in.Body.Enabled)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.WebReaderSettings]{Body: settingsOut(v)}, nil
	})

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		id, sum := "getReaderCopy", "The web reader's copy of one EPUB or FB2 file version, with scripts made inert (ADR-0131)"
		if method == http.MethodHead {
			id, sum = "headReaderCopy", "Headers for the web reader's copy of one file version"
		}
		method := method
		o := mediaOp(id, method, "/files/{fileId}/versions/{contentVersion}/reader-copy", sum, "application/octet-stream")
		o.Tags = []string{tag}
		huma.Register(api, o, func(ctx context.Context, in *fileIn) (*huma.StreamResponse, error) {
			return a.serveReaderCopy(ctx, method, in)
		})
	}
}

func (a *API) serveReaderCopy(ctx context.Context, method string, in *fileIn) (*huma.StreamResponse, error) {
	if !a.WebReader.Enabled(ctx) {
		return nil, a.fail(ctx, errWebReaderOff)
	}
	fileID, version := mustUUID(in.FileID), mustUUID(in.ContentVersion)
	target, err := a.Catalog.ResolveFile(ctx, principal(ctx).UserID, fileID, version)
	if err != nil {
		return nil, a.fail(ctx, err)
	}
	kind := readercopy.KindOf(ingest.EditionFormat(target.Filename))
	if kind == "" {
		return nil, a.fail(ctx, apperr.New(http.StatusNotFound, "no_reader_copy", "This format is read from the original file."))
	}
	if a.ReaderCopies == nil {
		return nil, a.fail(ctx, errNoReaderCache)
	}
	c, err := a.ReaderCopies.Get(ctx, fileID, version, kind, func() (io.ReaderAt, int64, io.Closer, error) {
		f, err := media.Open(a.Config.MediaRoots(), target.Locator, target.Size)
		return f, target.Size, f, err
	})
	if err != nil {
		if errors.Is(err, readercopy.ErrUnsafe) || errors.Is(err, readercopy.ErrLimit) {
			a.log.Warn("no reader copy", "file", fileID, "version", version, "error", err)
			return nil, a.fail(ctx, apperr.New(http.StatusUnprocessableEntity, "reader_copy_failed",
				"This book cannot be opened in the web reader. The original file can still be downloaded."))
		}
		var pe *apperr.Error
		if errors.As(err, &pe) || errors.Is(err, media.ErrUnavailable) || errors.Is(err, context.Canceled) {
			// The original could not be opened: the answer says why (toProblem).
			return nil, a.fail(ctx, err)
		}
		a.log.Error("reader copy could not be written", "request_id", requestID(ctx), "file", fileID, "version", version, "error", err)
		return nil, a.fail(ctx, cacheWriteFailed(err))
	}
	f, err := os.Open(c.Path)
	if err != nil {
		a.log.Error("reader copy could not be opened", "request_id", requestID(ctx), "file", fileID, "version", version, "error", err)
		return nil, a.fail(ctx, cacheWriteFailed(err))
	}
	plan := media.Decide(media.Request{Method: method, Range: in.Range, IfRange: in.IfRange, IfMatch: in.IfMatch, IfNoneMatch: in.IfNoneMatch},
		c.Size, c.ETag)
	switch plan.Status {
	case http.StatusBadRequest, http.StatusPreconditionFailed, http.StatusRequestedRangeNotSatisfiable:
		f.Close()
		pr := newProblem(plan.Status, plan.Code, plan.Detail)
		if plan.ContentRange != "" {
			pr.withHeader("Content-Range", plan.ContentRange)
		}
		return nil, a.toProblem(ctx, pr)
	}
	return &huma.StreamResponse{Body: func(hc huma.Context) {
		defer f.Close()
		h := hc.SetHeader
		h("ETag", c.ETag)
		h("Cache-Control", "private, no-store")
		h("Accept-Ranges", "bytes")
		h("Content-Disposition", "attachment")
		if plan.Status == http.StatusNotModified {
			hc.SetStatus(http.StatusNotModified)
			return
		}
		h("Content-Type", "application/octet-stream")
		h("Content-Length", strconv.FormatInt(plan.Length, 10))
		if plan.ContentRange != "" {
			h("Content-Range", plan.ContentRange)
		}
		hc.SetStatus(plan.Status)
		if plan.Body(method) {
			_ = media.Copy(hc.BodyWriter(), f, plan)
		}
	}}, nil
}
