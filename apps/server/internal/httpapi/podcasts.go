package httpapi

import (
	"context"
	"net/http"
	"os"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/media"
	"github.com/deranjer/ebooker/apps/server/internal/podcasts"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

type PodcastIn struct {
	PodcastID string `path:"podcastId" format:"uuid"`
}

type EpisodeIn struct {
	EpisodeID string `path:"episodeId" format:"uuid"`
}

type episodeContentIn struct {
	EpisodeID      string `path:"episodeId" format:"uuid"`
	ContentVersion string `path:"contentVersion" format:"uuid"`
	Range          string `header:"Range"`
	IfRange        string `header:"If-Range"`
	IfMatch        string `header:"If-Match"`
	IfNoneMatch    string `header:"If-None-Match"`
}

// managePodcast requires a visible podcast and management rights on its library.
func (a *API) managePodcast(ctx context.Context, id string) error {
	p, err := a.Podcasts.Visible(ctx, principal(ctx).UserID, mustUUID(id))
	if err != nil {
		return a.fail(ctx, err)
	}
	return a.manage(ctx, p.LibraryID)
}

func libraryQuery(ctx context.Context, a *API, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, a.fail(ctx, apperr.Validation("libraryId must be a UUID."))
	}
	return id, nil
}

// registerPodcasts mounts podcasts (ADR-0126). Anyone granted a podcast library can subscribe, refresh, download and
// listen; changing settings, unsubscribing, deleting files and scanning storage need an administrator with a grant.
func (a *API) registerPodcasts(api huma.API) {
	const tag = "podcasts"

	huma.Register(api, readOp(op("listPodcasts", http.MethodGet, "/podcasts", "Podcasts in the libraries you can open", tag)),
		func(ctx context.Context, in *struct {
			LibraryID           string `query:"libraryId" format:"uuid" doc:"Only this library"`
			IncludeUnsubscribed bool   `query:"includeUnsubscribed" doc:"Also list podcasts no longer refreshed"`
		}) (*bodyOut[wire.PodcastList], error) {
			var lib *uuid.UUID
			if in.LibraryID != "" {
				id, err := libraryQuery(ctx, a, in.LibraryID)
				if err != nil {
					return nil, err
				}
				lib = &id
			}
			p := principal(ctx)
			out, err := a.Podcasts.List(ctx, p.UserID, p.IsAdmin, lib, in.IncludeUnsubscribed)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.PodcastList]{Body: out}, nil
		})

	sub := writeOp(op("subscribePodcast", http.MethodPost, "/podcasts", "Subscribe a podcast library to a feed, or subscribe again to one it left", tag))
	sub.DefaultStatus = http.StatusCreated
	huma.Register(api, sub, func(ctx context.Context, in *struct{ Body wire.SubscribePodcast }) (*bodyOut[wire.Podcast], error) {
		lib, err := libraryQuery(ctx, a, in.Body.LibraryID)
		if err != nil {
			return nil, err
		}
		p := principal(ctx)
		out, err := a.Podcasts.Subscribe(ctx, p.UserID, p.IsAdmin, lib, in.Body.FeedURL)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.Podcast]{Body: out}, nil
	})

	huma.Register(api, readOp(op("getPodcast", http.MethodGet, "/podcasts/{podcastId}", "One podcast", tag)),
		func(ctx context.Context, in *PodcastIn) (*bodyOut[wire.Podcast], error) {
			p := principal(ctx)
			out, err := a.Podcasts.Get(ctx, p.UserID, p.IsAdmin, mustUUID(in.PodcastID))
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.Podcast]{Body: out}, nil
		})

	huma.Register(api, writeOp(op("setPodcastSettings", http.MethodPut, "/podcasts/{podcastId}/settings",
		"Change how a podcast refreshes, downloads and keeps files", tag)),
		func(ctx context.Context, in *struct {
			PodcastIn
			Body wire.PodcastSettings
		}) (*bodyOut[wire.Podcast], error) {
			if err := a.managePodcast(ctx, in.PodcastID); err != nil {
				return nil, err
			}
			out, err := a.Podcasts.UpdateSettings(ctx, principal(ctx).UserID, mustUUID(in.PodcastID), in.Body)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.Podcast]{Body: out}, nil
		})

	huma.Register(api, writeOp(op("refreshPodcast", http.MethodPost, "/podcasts/{podcastId}/refresh", "Fetch the feed now", tag)),
		func(ctx context.Context, in *PodcastIn) (*bodyOut[wire.Podcast], error) {
			p := principal(ctx)
			id := mustUUID(in.PodcastID)
			if _, err := a.Podcasts.Visible(ctx, p.UserID, id); err != nil {
				return nil, a.fail(ctx, err)
			}
			if err := a.Podcasts.Refresh(ctx, id); err != nil {
				return nil, a.fail(ctx, err)
			}
			out, err := a.Podcasts.Get(ctx, p.UserID, p.IsAdmin, id)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.Podcast]{Body: out}, nil
		})

	huma.Register(api, writeOp(op("addPodcastFeed", http.MethodPost, "/podcasts/{podcastId}/feed",
		"Give a podcast made from a storage folder its feed, matching its files to the feed's episodes (ADR-0143)", tag)),
		func(ctx context.Context, in *struct {
			PodcastIn
			Body wire.AddPodcastFeed
		}) (*bodyOut[wire.PodcastFeedAdded], error) {
			if err := a.managePodcast(ctx, in.PodcastID); err != nil {
				return nil, err
			}
			p := principal(ctx)
			id := mustUUID(in.PodcastID)
			out, err := a.Podcasts.AddFeed(ctx, p.UserID, id, in.Body.FeedURL)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			if out.Podcast, err = a.Podcasts.Get(ctx, p.UserID, p.IsAdmin, id); err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.PodcastFeedAdded]{Body: out}, nil
		})

	uns := writeOp(op("unsubscribePodcast", http.MethodPost, "/podcasts/{podcastId}/unsubscribe",
		"Stop refreshing a podcast; its episodes stay listed unless their files are deleted", tag))
	uns.DefaultStatus = http.StatusNoContent
	huma.Register(api, uns, func(ctx context.Context, in *struct {
		PodcastIn
		Body wire.Unsubscribe
	}) (*noContent, error) {
		if err := a.managePodcast(ctx, in.PodcastID); err != nil {
			return nil, err
		}
		return nil, a.fail2(ctx, a.Podcasts.Unsubscribe(ctx, mustUUID(in.PodcastID), in.Body.DeleteFiles))
	})

	huma.Register(api, readOp(op("listPodcastEpisodes", http.MethodGet, "/podcasts/{podcastId}/episodes", "A podcast's episodes, newest first", tag)),
		func(ctx context.Context, in *struct {
			PodcastIn
			PageQuery
			Show string `query:"show" enum:"all,downloaded,unlistened" default:"all"`
		}) (*bodyOut[wire.PodcastEpisodeList], error) {
			page, size := in.normalized()
			out, err := a.Podcasts.Episodes(ctx, principal(ctx).UserID, mustUUID(in.PodcastID), in.Show, page, size)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.PodcastEpisodeList]{Body: out}, nil
		})

	huma.Register(api, readOp(op("getPodcastEpisode", http.MethodGet, "/podcast-episodes/{episodeId}", "One episode with your progress", tag)),
		func(ctx context.Context, in *EpisodeIn) (*bodyOut[wire.PodcastEpisode], error) {
			out, _, err := a.Podcasts.Episode(ctx, principal(ctx).UserID, mustUUID(in.EpisodeID))
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.PodcastEpisode]{Body: out}, nil
		})

	dl := writeOp(op("downloadPodcastEpisode", http.MethodPost, "/podcast-episodes/{episodeId}/download",
		"Queue the episode's download; one queued, running or done is left as it is", tag))
	dl.DefaultStatus = http.StatusAccepted
	huma.Register(api, dl, func(ctx context.Context, in *EpisodeIn) (*bodyOut[wire.PodcastEpisode], error) {
		out, err := a.Podcasts.RequestDownload(ctx, principal(ctx).UserID, mustUUID(in.EpisodeID))
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.PodcastEpisode]{Body: out}, nil
	})

	del := writeOp(op("deletePodcastEpisodeDownload", http.MethodDelete, "/podcast-episodes/{episodeId}/download",
		"Delete the episode's downloaded file", tag))
	del.DefaultStatus = http.StatusNoContent
	huma.Register(api, del, func(ctx context.Context, in *EpisodeIn) (*noContent, error) {
		_, row, err := a.Podcasts.Episode(ctx, principal(ctx).UserID, mustUUID(in.EpisodeID))
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		if err := a.manage(ctx, row.LibraryID); err != nil {
			return nil, err
		}
		return nil, a.fail2(ctx, a.Podcasts.DeleteDownload(ctx, row.ID))
	})

	huma.Register(api, writeOp(op("setPodcastEpisodeProgress", http.MethodPut, "/podcast-episodes/{episodeId}/progress",
		"Record your place in an episode; the last write wins", tag)),
		func(ctx context.Context, in *struct {
			EpisodeIn
			Body wire.EpisodeProgress
		}) (*bodyOut[wire.PodcastEpisode], error) {
			out, err := a.Podcasts.SaveProgress(ctx, principal(ctx).UserID, mustUUID(in.EpisodeID), in.Body)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.PodcastEpisode]{Body: out}, nil
		})

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		method := method
		id, sum := "getPodcastEpisodeContent", "Downloaded episode audio for one content version"
		if method == http.MethodHead {
			id, sum = "headPodcastEpisodeContent", "Headers for downloaded episode audio"
		}
		o := mediaOp(id, method, "/podcast-episodes/{episodeId}/versions/{contentVersion}/content", sum, "application/octet-stream")
		o.Tags = []string{tag}
		huma.Register(api, o, func(ctx context.Context, in *episodeContentIn) (*huma.StreamResponse, error) {
			return a.serveEpisode(ctx, method, in)
		})
	}

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		method := method
		id := map[string]string{http.MethodGet: "getPodcastArtwork", http.MethodHead: "headPodcastArtwork"}[method]
		o := mediaOp(id, method, "/podcasts/{podcastId}/artwork", "Podcast artwork, as a JPEG the server made", "image/jpeg")
		o.Tags = []string{tag}
		huma.Register(api, o, func(ctx context.Context, in *PodcastIn) (*huma.StreamResponse, error) {
			return a.servePodcastArtwork(ctx, method, in)
		})
	}

	imp := writeOp(op("importPodcastOpml", http.MethodPost, "/podcasts/opml",
		"Subscribe a podcast library to every feed in an OPML file; episodes arrive with each feed's first refresh", tag))
	imp.MaxBodyBytes = podcasts.MaxOPMLBytes
	imp.RequestBody = &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
		"text/x-opml": {Schema: &huma.Schema{Type: "string", Format: "binary"}},
		"text/xml":    {Schema: &huma.Schema{Type: "string", Format: "binary"}}}}
	huma.Register(api, imp, func(ctx context.Context, in *struct {
		LibraryID string `query:"libraryId" format:"uuid" required:"true"`
		RawBody   []byte
	}) (*bodyOut[wire.OPMLImportResult], error) {
		lib, err := libraryQuery(ctx, a, in.LibraryID)
		if err != nil {
			return nil, err
		}
		out, err := a.Podcasts.ImportOPML(ctx, principal(ctx).UserID, lib, in.RawBody)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &bodyOut[wire.OPMLImportResult]{Body: out}, nil
	})

	exp := readOp(op("exportPodcastOpml", http.MethodGet, "/podcasts/opml", "A podcast library's subscriptions as OPML", tag))
	exp.Responses["200"] = &huma.Response{Description: "The subscription list, as an attachment",
		Headers: map[string]*huma.Param{"Content-Disposition": {Schema: &huma.Schema{Type: "string"}}},
		Content: map[string]*huma.MediaType{"text/x-opml": {Schema: &huma.Schema{Type: "string"}}}}
	huma.Register(api, exp, func(ctx context.Context, in *struct {
		LibraryID string `query:"libraryId" format:"uuid" required:"true"`
	}) (*huma.StreamResponse, error) {
		lib, err := libraryQuery(ctx, a, in.LibraryID)
		if err != nil {
			return nil, err
		}
		var name string
		if err := a.Pool.QueryRow(ctx, `SELECT name FROM libraries WHERE id = $1`, lib).Scan(&name); err != nil {
			return nil, a.fail(ctx, apperr.ErrNotFound)
		}
		body, err := a.Podcasts.ExportOPML(ctx, principal(ctx).UserID, lib, name)
		if err != nil {
			return nil, a.fail(ctx, err)
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			hc.SetHeader("Content-Type", "text/x-opml; charset=utf-8")
			hc.SetHeader("Content-Disposition", contentDisposition(name+" podcasts.opml"))
			hc.SetHeader("Cache-Control", "private, no-store")
			hc.SetHeader("Content-Length", strconv.Itoa(len(body)))
			hc.SetStatus(http.StatusOK)
			_, _ = hc.BodyWriter().Write(body)
		}}, nil
	})

	huma.Register(api, adminOp(writeOp(op("scanPodcastStorage", http.MethodPost, "/admin/libraries/{libraryId}/podcast-storage-scan",
		"Match a podcast library's folder to its records: link or add files already there, and mark missing ones", tag))),
		func(ctx context.Context, in *libIn) (*bodyOut[wire.PodcastStorageScan], error) {
			lib := mustUUID(in.LibraryID)
			if err := a.manage(ctx, lib); err != nil {
				return nil, err
			}
			out, err := a.Podcasts.ScanStorage(ctx, lib)
			if err != nil {
				return nil, a.fail(ctx, err)
			}
			return &bodyOut[wire.PodcastStorageScan]{Body: out}, nil
		})
}

func (a *API) serveEpisode(ctx context.Context, method string, in *episodeContentIn) (*huma.StreamResponse, error) {
	path, mime, etag, size, err := a.Podcasts.EpisodeFile(ctx, principal(ctx).UserID, mustUUID(in.EpisodeID), mustUUID(in.ContentVersion))
	if err != nil {
		return nil, a.fail(ctx, err)
	}
	f, err := media.Open(a.Config.MediaRoots(), path, size)
	if err != nil {
		return nil, a.fail(ctx, err)
	}
	plan := media.Decide(media.Request{Method: method, Range: in.Range, IfRange: in.IfRange, IfMatch: in.IfMatch, IfNoneMatch: in.IfNoneMatch}, size, etag)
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
		h("ETag", etag)
		h("Cache-Control", "private, no-store")
		h("Accept-Ranges", "bytes")
		if plan.Status == http.StatusNotModified {
			hc.SetStatus(http.StatusNotModified)
			return
		}
		h("Content-Type", mime)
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

func (a *API) servePodcastArtwork(ctx context.Context, method string, in *PodcastIn) (*huma.StreamResponse, error) {
	path, err := a.Podcasts.Artwork(ctx, principal(ctx).UserID, mustUUID(in.PodcastID))
	if err != nil {
		return nil, a.fail(ctx, err)
	}
	if !a.Config.MediaRoots().Allows(path) {
		return nil, a.fail(ctx, media.ErrUnavailable)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, a.fail(ctx, apperr.ErrNotFound)
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, a.fail(ctx, apperr.ErrNotFound)
	}
	return &huma.StreamResponse{Body: func(hc huma.Context) {
		defer f.Close()
		hc.SetHeader("Content-Type", "image/jpeg")
		hc.SetHeader("Content-Length", strconv.FormatInt(st.Size(), 10))
		hc.SetHeader("Cache-Control", "private, max-age=3600")
		hc.SetStatus(http.StatusOK)
		if method == http.MethodGet {
			_, _ = f.WriteTo(hc.BodyWriter())
		}
	}}, nil
}
