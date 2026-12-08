// Package podcasts subscribes to podcast feeds, downloads episodes into a podcast library and keeps each account's place
// in them (ADR-0126). Podcasts belong to a library whose content is "podcasts"; library grants decide who sees them.
// Business state lives in PostgreSQL; River jobs only wake refreshes and downloads.
package podcasts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/covers"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/media"
	"github.com/deranjer/ebooker/apps/server/internal/netguard"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

const (
	// MaxFeedBytes bounds one feed document.
	MaxFeedBytes = 20 << 20
	// MaxEpisodeBytes bounds one downloaded episode.
	MaxEpisodeBytes = 4 << 30
	// ListenedFraction is how far into an episode counts as finished.
	ListenedFraction = 0.95

	feedTimeout   = 60 * time.Second
	artworkFile   = "cover.jpg"
	userAgent     = "Litara-podcasts/1"
	stuckAfter    = 6 * time.Hour
	claimDuration = 30 * time.Minute
)

// Enqueuer wakes the workers inside the transaction that records the work.
type Enqueuer interface {
	EnqueuePodcastRefresh(ctx context.Context, tx pgx.Tx, podcastID uuid.UUID) error
	EnqueuePodcastDownload(ctx context.Context, tx pgx.Tx, episodeID uuid.UUID) error
}

// Options configure a Service.
type Options struct {
	Pool       *pgxpool.Pool
	MediaRoots media.Roots
	// AllowPrivate lets tests fetch from loopback. Production leaves it false.
	AllowPrivate bool
	Log          *slog.Logger
	Now          func() time.Time
}

type Service struct {
	pool   *pgxpool.Pool
	q      *sqlcgen.Queries
	roots  media.Roots
	feeds  *http.Client
	dl     *http.Client
	art    *covers.Fetcher
	log    *slog.Logger
	now    func() time.Time
	enq    Enqueuer
	feedMu chan struct{}
}

func New(o Options) *Service {
	s := &Service{pool: o.Pool, q: sqlcgen.New(o.Pool), roots: o.MediaRoots, log: o.Log, now: o.Now,
		feeds: netguard.NewClient(netguard.Options{AllowPrivate: o.AllowPrivate, Timeout: feedTimeout, MaxRedirects: 10}),
		dl:    netguard.NewClient(netguard.Options{AllowPrivate: o.AllowPrivate, HeaderTimeout: 60 * time.Second, MaxRedirects: 10}),
		art:   covers.NewFetcher(o.AllowPrivate), feedMu: make(chan struct{}, 4)}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.now == nil {
		s.now = func() time.Time { return time.Now().UTC() }
	}
	return s
}

// SetEnqueuer supplies the job client once it exists.
func (s *Service) SetEnqueuer(e Enqueuer) { s.enq = e }

var (
	errNotPodcastLibrary = apperr.New(http.StatusConflict, "not_a_podcast_library", "This library does not hold podcasts.")
	errAlreadySubscribed = apperr.New(http.StatusConflict, "already_subscribed", "This library is already subscribed to that feed.")
	errRootNotServed     = apperr.New(http.StatusConflict, "library_folder_not_served",
		"The library folder is not one the server may serve from; add it to LITARA_EXTRA_MEDIA_ROOTS.")
	errNotDownloadable = apperr.New(http.StatusConflict, "episode_not_downloadable", "The feed gives no address for this episode.")
	errNoFeed          = apperr.New(http.StatusConflict, "podcast_has_no_feed", "This podcast has no feed address.")
	errHasFeed         = apperr.New(http.StatusConflict, "podcast_has_feed", "This podcast already has a feed address.")
	errFeedInUse       = apperr.New(http.StatusConflict, "feed_in_use", "Another podcast in this library already uses that feed.")
)

func unavailable(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := apperr.As(err); ok {
		return err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	// The caller only sees "temporarily unavailable", so the cause goes to the server log.
	slog.Warn("podcasts: unavailable", "error", err)
	return apperr.ErrUnavailable
}

// ---- library and paths ------------------------------------------------------

// libraryRoot returns the folder of a podcast library, checked to be one the server may serve from.
func (s *Service) libraryRoot(ctx context.Context, lib uuid.UUID) (string, error) {
	content, err := s.q.GetLibraryContent(ctx, lib)
	if err != nil {
		return "", unavailable(err)
	}
	if content != "podcasts" {
		return "", errNotPodcastLibrary
	}
	cfg, err := s.q.GetLibraryConfig(ctx, lib)
	if err != nil {
		return "", unavailable(err)
	}
	root := filepath.Clean(cfg.RootPath)
	if !s.roots.Allows(root) {
		return "", errRootNotServed
	}
	return root, nil
}

func (s *Service) granted(ctx context.Context, user, lib uuid.UUID) error {
	ok, err := s.q.HasGrant(ctx, sqlcgen.HasGrantParams{UserID: user, LibraryID: lib})
	if err != nil {
		return apperr.ErrUnavailable
	}
	if !ok {
		return apperr.ErrAccessDenied
	}
	return nil
}

var reNotSlug = regexp.MustCompile(`[^a-z0-9]`)
var reNotName = regexp.MustCompile(`[^A-Za-z0-9]`)

// maxDirName is the longest podcast folder name in bytes, the usual file-system limit for one path element.
const maxDirName = 255

// validDirName reports whether name can be a podcast's folder: one plain, visible folder name with no control
// characters. Folders Litara creates use Slug; folders found by a storage scan keep the name they were given.
func validDirName(name string) bool {
	if len(name) > maxDirName || !utf8.ValidString(name) || !safeName(name) || name == ".." {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Slug is old Litara's folder name for a podcast title, so its downloads can be imported as they are.
func Slug(title string) string {
	s := reNotSlug.ReplaceAllString(strings.ToLower(title), "-")
	if len(s) > 50 {
		s = s[:50]
	}
	if strings.Trim(s, "-") == "" {
		return "podcast"
	}
	return s
}

// EpisodeFileBase is old Litara's file name for an episode GUID, without the extension.
func EpisodeFileBase(guid string) string {
	s := reNotName.ReplaceAllString(guid, "-")
	if len(s) > 80 {
		s = s[:80]
	}
	if strings.Trim(s, "-") == "" {
		return "episode"
	}
	return s
}

// safeName reports whether name is one plain file name inside a folder.
func safeName(name string) bool {
	return name != "" && name == filepath.Base(name) && !strings.HasPrefix(name, ".") &&
		!strings.ContainsAny(name, `/\:`) && !strings.ContainsRune(name, 0)
}

func (s *Service) freeDirName(ctx context.Context, q *sqlcgen.Queries, lib uuid.UUID, title string) (string, error) {
	base := Slug(title)
	for i := 1; i < 1000; i++ {
		name := base
		if i > 1 {
			suffix := "-" + strconv.Itoa(i)
			if len(base)+len(suffix) > 80 {
				name = base[:80-len(suffix)]
			}
			name += suffix
		}
		taken, err := q.PodcastDirTaken(ctx, sqlcgen.PodcastDirTakenParams{LibraryID: lib, DirName: name})
		if err != nil {
			return "", err
		}
		if !taken {
			return name, nil
		}
	}
	return "podcast-" + uuid.NewString()[:8], nil
}

// ---- reading ----------------------------------------------------------------

func ts(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.UTC().Format(time.RFC3339)
	return &v
}

func toWire(p sqlcgen.Podcast, counts sqlcgen.PodcastCountsRow, canManage bool) wire.Podcast {
	var keep *int
	if p.KeepLatestN != nil {
		v := int(*p.KeepLatestN)
		keep = &v
	}
	return wire.Podcast{
		ID: p.ID.String(), LibraryID: p.LibraryID.String(), FeedURL: p.FeedUrl, Title: p.Title, Description: p.Description,
		Author: p.Author, WebsiteURL: p.WebsiteUrl, HasArtwork: p.ArtworkFile != nil,
		RefreshIntervalMinutes: int(p.RefreshIntervalMinutes), DownloadPolicy: p.DownloadPolicy, RetentionPolicy: p.RetentionPolicy,
		KeepLatestN: keep, Subscribed: p.Subscribed, LastRefreshedAt: ts(p.LastRefreshedAt), NextRefreshAt: ts(p.NextRefreshAt),
		LastError: p.LastError, EpisodeCount: counts.EpisodeCount, DownloadedCount: counts.DownloadedCount,
		UnlistenedCount: counts.UnlistenedCount, CanManage: canManage,
	}
}

// List returns the podcasts the account can see, optionally in one library.
func (s *Service) List(ctx context.Context, user uuid.UUID, isAdmin bool, lib *uuid.UUID, includeUnsubscribed bool) (wire.PodcastList, error) {
	var l uuid.NullUUID
	if lib != nil {
		l = uuid.NullUUID{UUID: *lib, Valid: true}
	}
	rows, err := s.q.ListPodcastsForUser(ctx, sqlcgen.ListPodcastsForUserParams{UserID: user, LibraryID: l, IncludeUnsubscribed: includeUnsubscribed})
	if err != nil {
		return wire.PodcastList{}, unavailable(err)
	}
	out := wire.PodcastList{Items: make([]wire.Podcast, 0, len(rows))}
	for _, r := range rows {
		p := sqlcgen.Podcast{ID: r.ID, LibraryID: r.LibraryID, FeedUrl: r.FeedUrl, Title: r.Title, Description: r.Description,
			Author: r.Author, WebsiteUrl: r.WebsiteUrl, ArtworkUrl: r.ArtworkUrl, ArtworkFile: r.ArtworkFile, DirName: r.DirName,
			RefreshIntervalMinutes: r.RefreshIntervalMinutes, DownloadPolicy: r.DownloadPolicy, RetentionPolicy: r.RetentionPolicy,
			KeepLatestN: r.KeepLatestN, Subscribed: r.Subscribed, LastRefreshedAt: r.LastRefreshedAt, NextRefreshAt: r.NextRefreshAt,
			LastError: r.LastError}
		out.Items = append(out.Items, toWire(p, sqlcgen.PodcastCountsRow{EpisodeCount: r.EpisodeCount,
			DownloadedCount: r.DownloadedCount, UnlistenedCount: r.UnlistenedCount}, isAdmin))
	}
	return out, nil
}

// Visible returns a podcast the account is granted, or not found.
func (s *Service) Visible(ctx context.Context, user, id uuid.UUID) (sqlcgen.Podcast, error) {
	p, err := s.q.GetPodcastForUser(ctx, sqlcgen.GetPodcastForUserParams{UserID: user, ID: id})
	return p, unavailable(err)
}

// Get returns one podcast with the account's counts.
func (s *Service) Get(ctx context.Context, user uuid.UUID, isAdmin bool, id uuid.UUID) (wire.Podcast, error) {
	p, err := s.Visible(ctx, user, id)
	if err != nil {
		return wire.Podcast{}, err
	}
	return s.wireOf(ctx, user, isAdmin, p)
}

func (s *Service) wireOf(ctx context.Context, user uuid.UUID, isAdmin bool, p sqlcgen.Podcast) (wire.Podcast, error) {
	c, err := s.q.PodcastCounts(ctx, sqlcgen.PodcastCountsParams{PodcastID: p.ID, UserID: user})
	if err != nil {
		return wire.Podcast{}, unavailable(err)
	}
	return toWire(p, c, isAdmin), nil
}

func episodeWire(e sqlcgen.PodcastEpisode, pos *int64, listened *bool, progAt *time.Time) wire.PodcastEpisode {
	out := wire.PodcastEpisode{
		ID: e.ID.String(), PodcastID: e.PodcastID.String(), Title: e.Title, Description: e.Description,
		PublishedAt: ts(e.PublishedAt), DurationMs: e.DurationMs, DownloadStatus: e.DownloadStatus, DownloadError: e.DownloadError,
		Downloadable: e.AudioUrl != nil, FileSize: e.FileSize, MIME: e.Mime, ProgressUpdatedAt: ts(progAt),
	}
	if e.ContentVersion.Valid && e.DownloadStatus == "downloaded" {
		v := e.ContentVersion.UUID.String()
		out.ContentVersion = &v
	}
	if pos != nil {
		out.PositionMs = *pos
	}
	if listened != nil {
		out.Listened = *listened
	}
	return out
}

func episodeOfUserRow(r sqlcgen.GetEpisodeForUserRow) sqlcgen.PodcastEpisode {
	return sqlcgen.PodcastEpisode{ID: r.ID, PodcastID: r.PodcastID, Guid: r.Guid, Title: r.Title, Description: r.Description,
		PublishedAt: r.PublishedAt, DurationMs: r.DurationMs, AudioUrl: r.AudioUrl, DownloadStatus: r.DownloadStatus,
		DownloadError: r.DownloadError, FileName: r.FileName, FileSize: r.FileSize, Mime: r.Mime, ContentVersion: r.ContentVersion,
		DownloadedAt: r.DownloadedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// Episodes lists a podcast's episodes, newest first, with the account's progress.
func (s *Service) Episodes(ctx context.Context, user, podcast uuid.UUID, show string, page, size int) (wire.PodcastEpisodeList, error) {
	if _, err := s.Visible(ctx, user, podcast); err != nil {
		return wire.PodcastEpisodeList{}, err
	}
	total, err := s.q.CountEpisodesForUser(ctx, sqlcgen.CountEpisodesForUserParams{UserID: user, PodcastID: podcast, Show: show})
	if err != nil {
		return wire.PodcastEpisodeList{}, unavailable(err)
	}
	rows, err := s.q.ListEpisodesForUser(ctx, sqlcgen.ListEpisodesForUserParams{UserID: user, PodcastID: podcast, Show: show,
		MaxRows: int32(size), SkipRows: int32(page * size)})
	if err != nil {
		return wire.PodcastEpisodeList{}, unavailable(err)
	}
	out := wire.PodcastEpisodeList{Items: make([]wire.PodcastEpisode, 0, len(rows)), Total: total, Page: int64(page), Size: int64(size)}
	for _, r := range rows {
		e := sqlcgen.PodcastEpisode{ID: r.ID, PodcastID: r.PodcastID, Guid: r.Guid, Title: r.Title, Description: r.Description,
			PublishedAt: r.PublishedAt, DurationMs: r.DurationMs, AudioUrl: r.AudioUrl, DownloadStatus: r.DownloadStatus,
			DownloadError: r.DownloadError, FileName: r.FileName, FileSize: r.FileSize, Mime: r.Mime, ContentVersion: r.ContentVersion}
		out.Items = append(out.Items, episodeWire(e, r.ProgressMs, r.Listened, r.ProgressUpdatedAt))
	}
	return out, nil
}

// Episode returns one visible episode with the account's progress.
func (s *Service) Episode(ctx context.Context, user, id uuid.UUID) (wire.PodcastEpisode, sqlcgen.GetEpisodeForUserRow, error) {
	r, err := s.q.GetEpisodeForUser(ctx, sqlcgen.GetEpisodeForUserParams{UserID: user, ID: id})
	if err != nil {
		return wire.PodcastEpisode{}, r, unavailable(err)
	}
	return episodeWire(episodeOfUserRow(r), r.ProgressMs, r.Listened, r.ProgressUpdatedAt), r, nil
}

// ---- subscribing ------------------------------------------------------------

func (s *Service) fetchFeed(ctx context.Context, raw string) (Feed, error) {
	u, err := netguard.Parse(raw)
	if err != nil {
		return Feed{}, apperr.Validation("The feed address must be a public http or https URL.")
	}
	select {
	case s.feedMu <- struct{}{}:
		defer func() { <-s.feedMu }()
	case <-ctx.Done():
		return Feed{}, ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Feed{}, apperr.Validation("The feed address is not valid.")
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.5")
	resp, err := s.feeds.Do(req)
	if err != nil {
		if netguard.Forbidden(err) {
			return Feed{}, feedError(netguard.ErrForbiddenAddress.Error())
		}
		return Feed{}, feedError("Could not reach the feed.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Feed{}, feedError(fmt.Sprintf("The feed site answered %d.", resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxFeedBytes+1))
	if err != nil {
		return Feed{}, feedError("Could not read the feed.")
	}
	if len(data) > MaxFeedBytes {
		return Feed{}, feedError(fmt.Sprintf("The feed is larger than %d MiB.", MaxFeedBytes>>20))
	}
	f, err := ParseFeed(data)
	if err != nil {
		return Feed{}, feedError(err.Error())
	}
	return f, nil
}

func feedError(detail string) error {
	return apperr.New(http.StatusUnprocessableEntity, "feed_unusable", detail)
}

// Subscribe adds a feed to a podcast library, or subscribes again to one the library had left.
func (s *Service) Subscribe(ctx context.Context, user uuid.UUID, isAdmin bool, lib uuid.UUID, feedURL string) (wire.Podcast, error) {
	if err := s.granted(ctx, user, lib); err != nil {
		return wire.Podcast{}, err
	}
	if _, err := s.libraryRoot(ctx, lib); err != nil {
		return wire.Podcast{}, err
	}
	feedURL = strings.TrimSpace(feedURL)
	if _, err := netguard.Parse(feedURL); err != nil {
		return wire.Podcast{}, apperr.Validation("The feed address must be a public http or https URL.")
	}
	if existing, err := s.q.GetPodcastByFeed(ctx, sqlcgen.GetPodcastByFeedParams{LibraryID: lib, FeedUrl: &feedURL}); err == nil {
		if existing.Subscribed {
			return wire.Podcast{}, errAlreadySubscribed
		}
		now := s.now()
		if _, err := s.q.SetPodcastSubscribed(ctx, sqlcgen.SetPodcastSubscribedParams{ID: existing.ID, Subscribed: true, NextRefreshAt: &now}); err != nil {
			return wire.Podcast{}, unavailable(err)
		}
		if err := s.Refresh(ctx, existing.ID); err != nil {
			s.log.Warn("podcast refresh after resubscribe", "podcast_id", existing.ID, "error", err)
		}
		p, err := s.q.GetPodcast(ctx, existing.ID)
		if err != nil {
			return wire.Podcast{}, unavailable(err)
		}
		return s.wireOf(ctx, user, isAdmin, p)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return wire.Podcast{}, unavailable(err)
	}
	feed, err := s.fetchFeed(ctx, feedURL)
	if err != nil {
		return wire.Podcast{}, err
	}
	title := feed.Title
	if title == "" {
		title = feedURL
	}
	p, err := s.insertPodcast(ctx, lib, &feedURL, title, user, feed)
	if err != nil {
		return wire.Podcast{}, err
	}
	if err := s.applyFeed(ctx, p, feed); err != nil {
		return wire.Podcast{}, err
	}
	p, err = s.q.GetPodcast(ctx, p.ID)
	if err != nil {
		return wire.Podcast{}, unavailable(err)
	}
	return s.wireOf(ctx, user, isAdmin, p)
}

func optional(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func (s *Service) insertPodcast(ctx context.Context, lib uuid.UUID, feedURL *string, title string, user uuid.UUID, feed Feed) (sqlcgen.Podcast, error) {
	var p sqlcgen.Podcast
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		dir, err := s.freeDirName(ctx, q, lib, title)
		if err != nil {
			return err
		}
		var by uuid.NullUUID
		if user != uuid.Nil {
			by = uuid.NullUUID{UUID: user, Valid: true}
		}
		var next *time.Time
		if feedURL != nil {
			n := s.now()
			next = &n
		}
		p, err = q.InsertPodcast(ctx, sqlcgen.InsertPodcastParams{ID: uuid.New(), LibraryID: lib, FeedUrl: feedURL, Title: title,
			Description: optional(feed.Description), Author: optional(feed.Author), WebsiteUrl: optional(feed.Website),
			ArtworkUrl: optional(feed.Artwork), DirName: dir, Subscribed: feedURL != nil, SubscribedBy: by, NextRefreshAt: next})
		return err
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return p, errAlreadySubscribed
	}
	return p, unavailable(err)
}

// Refresh fetches a podcast's feed now and records new episodes.
func (s *Service) Refresh(ctx context.Context, id uuid.UUID) error {
	p, err := s.q.GetPodcast(ctx, id)
	if err != nil {
		return unavailable(err)
	}
	if p.FeedUrl == nil {
		return errNoFeed
	}
	feed, ferr := s.fetchFeed(ctx, *p.FeedUrl)
	if ferr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := ferr.Error()
		if e, ok := apperr.As(ferr); ok {
			msg = e.Detail
		}
		retry := time.Duration(p.RefreshIntervalMinutes/4) * time.Minute
		if retry < 15*time.Minute {
			retry = 15 * time.Minute
		}
		var next *time.Time
		if p.Subscribed {
			n := s.now().Add(retry)
			next = &n
		}
		if err := s.q.SetPodcastRefreshFailed(ctx, sqlcgen.SetPodcastRefreshFailedParams{ID: id, LastError: &msg, NextRefreshAt: next}); err != nil {
			return unavailable(err)
		}
		return ferr
	}
	return s.applyFeed(ctx, p, feed)
}

// applyFeed records the feed's details and episodes, queues downloads by policy, stores artwork and applies retention.
func (s *Service) applyFeed(ctx context.Context, p sqlcgen.Podcast, feed Feed) error {
	now := s.now()
	next := now.Add(time.Duration(p.RefreshIntervalMinutes) * time.Minute)
	keep := func(v string, old *string) *string {
		if strings.TrimSpace(v) == "" {
			return old
		}
		return &v
	}
	title := feed.Title
	if title == "" {
		title = p.Title
	}
	var nextp *time.Time
	if p.Subscribed {
		nextp = &next
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		p, err = q.UpdatePodcastFromFeed(ctx, sqlcgen.UpdatePodcastFromFeedParams{ID: p.ID, Title: title,
			Description: keep(feed.Description, p.Description), Author: keep(feed.Author, p.Author),
			WebsiteUrl: keep(feed.Website, p.WebsiteUrl), ArtworkUrl: keep(feed.Artwork, p.ArtworkUrl), Now: now, NextRefreshAt: next})
		if err != nil {
			return err
		}
		if nextp == nil {
			if _, err := q.SetPodcastSubscribed(ctx, sqlcgen.SetPodcastSubscribedParams{ID: p.ID, Subscribed: false}); err != nil {
				return err
			}
		}
		seen := map[string]bool{}
		for _, e := range feed.Episodes {
			if seen[e.GUID] {
				continue
			}
			seen[e.GUID] = true
			audio := e.AudioURL
			if _, err := q.UpsertEpisodeFromFeed(ctx, sqlcgen.UpsertEpisodeFromFeedParams{PodcastID: p.ID, Guid: e.GUID,
				Title: e.Title, Description: optional(e.Description), PublishedAt: e.Published, DurationMs: e.DurationMs,
				AudioUrl: &audio}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		return s.queueByPolicy(ctx, tx, q, p)
	})
	if err != nil {
		return unavailable(err)
	}
	s.storeArtwork(ctx, p)
	return s.ApplyRetention(ctx, p.ID)
}

// queueByPolicy marks the episodes the download policy wants and wakes the download worker for each.
func (s *Service) queueByPolicy(ctx context.Context, tx pgx.Tx, q *sqlcgen.Queries, p sqlcgen.Podcast) error {
	if p.DownloadPolicy == "manual" || !p.Subscribed {
		return nil
	}
	eps, err := q.ListEpisodesByNewest(ctx, p.ID)
	if err != nil {
		return err
	}
	limit := len(eps)
	if p.DownloadPolicy == "latest_n" && p.KeepLatestN != nil && int(*p.KeepLatestN) < limit {
		limit = int(*p.KeepLatestN)
	}
	for _, e := range eps[:limit] {
		if e.DownloadStatus != "not_downloaded" || e.AudioUrl == nil {
			continue
		}
		if _, err := q.MarkEpisodePending(ctx, e.ID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return err
		}
		if s.enq != nil {
			if err := s.enq.EnqueuePodcastDownload(ctx, tx, e.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) podcastDir(ctx context.Context, p sqlcgen.Podcast) (string, error) {
	root, err := s.libraryRoot(ctx, p.LibraryID)
	if err != nil {
		return "", err
	}
	if !validDirName(p.DirName) {
		return "", apperr.ErrUnavailable
	}
	return filepath.Join(root, p.DirName), nil
}

func (s *Service) storeArtwork(ctx context.Context, p sqlcgen.Podcast) {
	if p.ArtworkUrl == nil {
		return
	}
	dir, err := s.podcastDir(ctx, p)
	if err != nil {
		return
	}
	data, err := s.art.Get(ctx, *p.ArtworkUrl)
	if err != nil {
		s.log.Info("podcast artwork not stored", "podcast_id", p.ID, "error", err)
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.log.Warn("podcast folder", "podcast_id", p.ID, "error", err)
		return
	}
	if err := writeAtomic(filepath.Join(dir, artworkFile), data); err != nil {
		s.log.Warn("podcast artwork", "podcast_id", p.ID, "error", err)
		return
	}
	name := artworkFile
	_ = s.q.SetPodcastArtworkFile(ctx, sqlcgen.SetPodcastArtworkFileParams{ID: p.ID, ArtworkFile: &name})
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Artwork returns the stored artwork file of a visible podcast.
func (s *Service) Artwork(ctx context.Context, user, id uuid.UUID) (string, error) {
	p, err := s.Visible(ctx, user, id)
	if err != nil {
		return "", err
	}
	if p.ArtworkFile == nil || !safeName(*p.ArtworkFile) {
		return "", apperr.ErrNotFound
	}
	dir, err := s.podcastDir(ctx, p)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, *p.ArtworkFile), nil
}

// ---- settings ---------------------------------------------------------------

// UpdateSettings changes how a podcast refreshes, downloads and keeps files. The caller has checked management rights.
func (s *Service) UpdateSettings(ctx context.Context, user uuid.UUID, id uuid.UUID, in wire.PodcastSettings) (wire.Podcast, error) {
	needN := in.DownloadPolicy == "latest_n" || in.RetentionPolicy == "keep_latest_n"
	if needN && in.KeepLatestN == nil {
		return wire.Podcast{}, apperr.Validation("keepLatestN is required by latest_n and keep_latest_n.")
	}
	var n *int32
	if in.KeepLatestN != nil {
		v := int32(*in.KeepLatestN)
		n = &v
	}
	var p sqlcgen.Podcast
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		p, err = q.UpdatePodcastSettings(ctx, sqlcgen.UpdatePodcastSettingsParams{ID: id, RefreshIntervalMinutes: int32(in.RefreshIntervalMinutes),
			DownloadPolicy: in.DownloadPolicy, RetentionPolicy: in.RetentionPolicy, KeepLatestN: n})
		if err != nil {
			return err
		}
		return s.queueByPolicy(ctx, tx, q, p)
	})
	if err != nil {
		return wire.Podcast{}, unavailable(err)
	}
	if err := s.ApplyRetention(ctx, id); err != nil {
		return wire.Podcast{}, err
	}
	return s.wireOf(ctx, user, true, p)
}

// AddFeed gives a podcast made from a storage folder its feed (ADR-0143). The podcast keeps its folder; its stored
// files are matched to the feed's episodes by AddFeed's best-effort rules, and those left over stay local episodes.
// The caller has checked management rights.
func (s *Service) AddFeed(ctx context.Context, user, id uuid.UUID, feedURL string) (wire.PodcastFeedAdded, error) {
	var out wire.PodcastFeedAdded
	p, err := s.q.GetPodcast(ctx, id)
	if err != nil {
		return out, unavailable(err)
	}
	if p.FeedUrl != nil {
		return out, errHasFeed
	}
	feedURL = strings.TrimSpace(feedURL)
	if _, err := netguard.Parse(feedURL); err != nil {
		return out, apperr.Validation("The feed address must be a public http or https URL.")
	}
	if _, err := s.q.GetPodcastByFeed(ctx, sqlcgen.GetPodcastByFeedParams{LibraryID: p.LibraryID, FeedUrl: &feedURL}); err == nil {
		return out, errFeedInUse
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, unavailable(err)
	}
	feed, err := s.fetchFeed(ctx, feedURL)
	if err != nil {
		return out, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var by uuid.NullUUID
		if user != uuid.Nil {
			by = uuid.NullUUID{UUID: user, Valid: true}
		}
		p, err = q.SetPodcastFeed(ctx, sqlcgen.SetPodcastFeedParams{ID: id, FeedUrl: &feedURL, SubscribedBy: by})
		if errors.Is(err, pgx.ErrNoRows) {
			return errHasFeed
		}
		if err != nil {
			return err
		}
		eps, err := q.ListEpisodesByNewest(ctx, id)
		if err != nil {
			return err
		}
		inFeed := map[string]bool{}
		var cands []matchCandidate
		for _, e := range feed.Episodes {
			if !inFeed[e.GUID] {
				inFeed[e.GUID] = true
				cands = append(cands, matchCandidate{GUID: e.GUID, Title: e.Title})
			}
		}
		var local []sqlcgen.PodcastEpisode
		var bases []string
		for _, e := range eps {
			if e.FileName == nil || inFeed[e.Guid] {
				continue
			}
			local = append(local, e)
			bases = append(bases, strings.TrimSuffix(*e.FileName, filepath.Ext(*e.FileName)))
		}
		matched := matchFiles(bases, cands)
		for f, c := range matched {
			if err := q.SetEpisodeGuid(ctx, sqlcgen.SetEpisodeGuidParams{ID: local[f].ID, Guid: cands[c].GUID}); err != nil {
				return err
			}
		}
		out.MatchedEpisodes = len(matched)
		out.UnmatchedFiles = len(local) - len(matched)
		return nil
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return out, errFeedInUse
	}
	if err != nil {
		if errors.Is(err, errHasFeed) {
			return out, err
		}
		return out, unavailable(err)
	}
	if err := s.applyFeed(ctx, p, feed); err != nil {
		return out, err
	}
	return out, nil
}

// Unsubscribe stops refreshing a podcast. Its episodes stay listed; deleteFiles also removes what was downloaded.
func (s *Service) Unsubscribe(ctx context.Context, id uuid.UUID, deleteFiles bool) error {
	p, err := s.q.SetPodcastSubscribed(ctx, sqlcgen.SetPodcastSubscribedParams{ID: id, Subscribed: false})
	if err != nil {
		return unavailable(err)
	}
	if !deleteFiles {
		return nil
	}
	dir, err := s.podcastDir(ctx, p)
	if err != nil {
		return err
	}
	eps, err := s.q.ListStoredEpisodes(ctx, id)
	if err != nil {
		return unavailable(err)
	}
	for _, e := range eps {
		if err := s.removeFile(ctx, dir, e); err != nil {
			return err
		}
	}
	if p.ArtworkFile != nil && safeName(*p.ArtworkFile) {
		_ = os.Remove(filepath.Join(dir, *p.ArtworkFile))
		_ = s.q.SetPodcastArtworkFile(ctx, sqlcgen.SetPodcastArtworkFileParams{ID: id})
	}
	_ = os.Remove(dir) // only when empty
	return nil
}

// removeFile deletes an episode's stored file and records it as not downloaded.
func (s *Service) removeFile(ctx context.Context, dir string, e sqlcgen.PodcastEpisode) error {
	if e.FileName != nil && safeName(*e.FileName) {
		if err := os.Remove(filepath.Join(dir, *e.FileName)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return apperr.New(http.StatusServiceUnavailable, "file_not_removed", "The episode file could not be deleted.")
		}
	}
	return unavailable(s.q.ClearEpisodeFile(ctx, e.ID))
}

// DeleteDownload removes one episode's file. The caller has checked management rights.
func (s *Service) DeleteDownload(ctx context.Context, id uuid.UUID) error {
	e, err := s.q.GetEpisode(ctx, id)
	if err != nil {
		return unavailable(err)
	}
	p, err := s.q.GetPodcast(ctx, e.PodcastID)
	if err != nil {
		return unavailable(err)
	}
	dir, err := s.podcastDir(ctx, p)
	if err != nil {
		return err
	}
	return s.removeFile(ctx, dir, e)
}

// ApplyRetention enforces keep_latest_n: only the newest N downloaded episodes keep their files.
func (s *Service) ApplyRetention(ctx context.Context, id uuid.UUID) error {
	p, err := s.q.GetPodcast(ctx, id)
	if err != nil {
		return unavailable(err)
	}
	if p.RetentionPolicy != "keep_latest_n" || p.KeepLatestN == nil {
		return nil
	}
	eps, err := s.q.ListEpisodesByNewest(ctx, id)
	if err != nil {
		return unavailable(err)
	}
	dir, err := s.podcastDir(ctx, p)
	if err != nil {
		return err
	}
	kept := 0
	for _, e := range eps {
		if e.DownloadStatus != "downloaded" {
			continue
		}
		if kept < int(*p.KeepLatestN) {
			kept++
			continue
		}
		if err := s.removeFile(ctx, dir, e); err != nil {
			return err
		}
	}
	return nil
}

// ---- downloads --------------------------------------------------------------

// RequestDownload queues one episode. Downloading an episode that is queued, running or done changes nothing.
func (s *Service) RequestDownload(ctx context.Context, user, id uuid.UUID) (wire.PodcastEpisode, error) {
	_, row, err := s.Episode(ctx, user, id)
	if err != nil {
		return wire.PodcastEpisode{}, err
	}
	if row.AudioUrl == nil {
		return wire.PodcastEpisode{}, errNotDownloadable
	}
	if _, err := s.libraryRoot(ctx, row.LibraryID); err != nil {
		return wire.PodcastEpisode{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.q.WithTx(tx).MarkEpisodePending(ctx, id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if s.enq == nil {
			return nil
		}
		return s.enq.EnqueuePodcastDownload(ctx, tx, id)
	})
	if err != nil {
		return wire.PodcastEpisode{}, unavailable(err)
	}
	out, _, err := s.Episode(ctx, user, id)
	return out, err
}

var audioExt = map[string]string{
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".m4b": "audio/mp4", ".mp4": "audio/mp4", ".aac": "audio/aac",
	".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg", ".flac": "audio/flac", ".wav": "audio/wav",
}

var typeExt = map[string]string{
	"audio/mpeg": ".mp3", "audio/mp3": ".mp3", "audio/x-mp3": ".mp3", "audio/mpeg3": ".mp3",
	"audio/mp4": ".m4a", "audio/x-m4a": ".m4a", "audio/m4a": ".m4a", "video/mp4": ".mp4", "audio/aac": ".aac",
	"audio/ogg": ".ogg", "audio/opus": ".opus", "audio/flac": ".flac", "audio/x-flac": ".flac", "audio/wav": ".wav", "audio/x-wav": ".wav",
}

// AudioMIME is the type served for a stored file name.
func AudioMIME(name string) (string, bool) {
	m, ok := audioExt[strings.ToLower(filepath.Ext(name))]
	return m, ok
}

func extensionFor(rawURL, contentType string) string {
	if u, err := netguard.Parse(rawURL); err == nil {
		if ext := strings.ToLower(filepath.Ext(u.Path)); audioExt[ext] != "" {
			return ext
		}
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if ext := typeExt[ct]; ext != "" {
		return ext
	}
	return ".mp3"
}

// permanentError is a download failure that retrying will not fix.
type permanentError struct{ msg string }

func (e permanentError) Error() string { return e.msg }

// IsPermanent reports whether a download error should not be retried.
func IsPermanent(err error) bool {
	var p permanentError
	return errors.As(err, &p)
}

// RunDownload downloads one queued episode. A failure records the reason; a transient one is returned for a retry.
func (s *Service) RunDownload(ctx context.Context, id uuid.UUID) error {
	e, err := s.q.MarkEpisodeDownloading(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // done, removed or no longer wanted
	}
	if err != nil {
		return err
	}
	derr := s.download(ctx, e)
	if derr == nil {
		return nil
	}
	if ctx.Err() != nil && !IsPermanent(derr) {
		return derr // shutdown or timeout: leave it downloading so River's retry resumes it
	}
	msg := derr.Error()
	if ae, ok := apperr.As(derr); ok {
		msg = ae.Detail
	}
	if err := s.q.MarkEpisodeFailed(context.WithoutCancel(ctx), sqlcgen.MarkEpisodeFailedParams{ID: id, DownloadError: &msg}); err != nil {
		return err
	}
	if IsPermanent(derr) {
		return nil
	}
	return derr
}

func (s *Service) download(ctx context.Context, e sqlcgen.PodcastEpisode) error {
	if e.AudioUrl == nil {
		return permanentError{"The feed gives no address for this episode."}
	}
	p, err := s.q.GetPodcast(ctx, e.PodcastID)
	if err != nil {
		return err
	}
	dir, err := s.podcastDir(ctx, p)
	if err != nil {
		return permanentError{err.Error()}
	}
	u, err := netguard.Parse(*e.AudioUrl)
	if err != nil {
		return permanentError{"The episode address is not a public http or https URL."}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return permanentError{"The episode address is not valid."}
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := s.dl.Do(req)
	if err != nil {
		if netguard.Forbidden(err) {
			return permanentError{netguard.ErrForbiddenAddress.Error()}
		}
		return fmt.Errorf("could not reach the episode address")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg := fmt.Sprintf("The episode site answered %d.", resp.StatusCode)
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			return permanentError{msg}
		}
		return errors.New(msg)
	}
	if resp.ContentLength > MaxEpisodeBytes {
		return permanentError{fmt.Sprintf("The episode is larger than %d GiB.", MaxEpisodeBytes>>30)}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create the podcast folder")
	}
	ext := extensionFor(*e.AudioUrl, resp.Header.Get("Content-Type"))
	name, err := s.freeFileName(ctx, e, ext)
	if err != nil {
		return err
	}
	final := filepath.Join(dir, name)
	tmp := filepath.Join(dir, "."+name+".part")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("could not write to the podcast folder")
	}
	n, cerr := io.Copy(f, io.LimitReader(resp.Body, MaxEpisodeBytes+1))
	if serr := f.Sync(); cerr == nil {
		cerr = serr
	}
	if ferr := f.Close(); cerr == nil {
		cerr = ferr
	}
	if cerr != nil {
		os.Remove(tmp)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("the download was interrupted")
	}
	if n > MaxEpisodeBytes {
		os.Remove(tmp)
		return permanentError{fmt.Sprintf("The episode is larger than %d GiB.", MaxEpisodeBytes>>30)}
	}
	if resp.ContentLength > 0 && n != resp.ContentLength {
		os.Remove(tmp)
		return fmt.Errorf("the download ended early")
	}
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("could not store the episode")
	}
	mime, _ := AudioMIME(name)
	cv := uuid.New()
	if _, err := s.q.MarkEpisodeDownloaded(context.WithoutCancel(ctx), sqlcgen.MarkEpisodeDownloadedParams{ID: e.ID, FileName: &name, FileSize: &n,
		Mime: &mime, ContentVersion: uuid.NullUUID{UUID: cv, Valid: true}}); err != nil {
		return err
	}
	if e.FileName != nil && *e.FileName != name && safeName(*e.FileName) {
		_ = os.Remove(filepath.Join(dir, *e.FileName))
	}
	return s.ApplyRetention(context.WithoutCancel(ctx), p.ID)
}

// freeFileName is old Litara's name for the episode, made unique within the podcast.
func (s *Service) freeFileName(ctx context.Context, e sqlcgen.PodcastEpisode, ext string) (string, error) {
	base := EpisodeFileBase(e.Guid)
	for _, name := range []string{base + ext, base + "-" + e.ID.String()[:8] + ext} {
		other, err := s.q.GetEpisodeByFile(ctx, sqlcgen.GetEpisodeByFileParams{PodcastID: e.PodcastID, FileName: &name})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && other.ID == e.ID {
			return name, nil
		}
		if err != nil {
			return "", err
		}
	}
	return e.ID.String() + ext, nil
}

// EpisodeFile resolves the stored file of a visible, downloaded episode at the given content version.
func (s *Service) EpisodeFile(ctx context.Context, user, id, version uuid.UUID) (path, mime, etag string, size int64, err error) {
	r, err := s.q.GetEpisodeForUser(ctx, sqlcgen.GetEpisodeForUserParams{UserID: user, ID: id})
	if err != nil {
		return "", "", "", 0, unavailable(err)
	}
	if r.DownloadStatus != "downloaded" || !r.ContentVersion.Valid || r.ContentVersion.UUID != version ||
		r.FileName == nil || r.FileSize == nil || !safeName(*r.FileName) {
		return "", "", "", 0, apperr.ErrNotFound
	}
	root, err := s.libraryRoot(ctx, r.LibraryID)
	if err != nil {
		return "", "", "", 0, err
	}
	if !validDirName(r.DirName) {
		return "", "", "", 0, apperr.ErrUnavailable
	}
	mime = "application/octet-stream"
	if r.Mime != nil {
		mime = *r.Mime
	}
	return filepath.Join(root, r.DirName, *r.FileName), mime, `"` + version.String() + `"`, *r.FileSize, nil
}

// ---- progress ---------------------------------------------------------------

// SaveProgress records the account's place in an episode. Episodes are single files, so the last write wins.
func (s *Service) SaveProgress(ctx context.Context, user, id uuid.UUID, in wire.EpisodeProgress) (wire.PodcastEpisode, error) {
	_, row, err := s.Episode(ctx, user, id)
	if err != nil {
		return wire.PodcastEpisode{}, err
	}
	pos := in.PositionMs
	if row.DurationMs != nil && *row.DurationMs > 0 && pos > *row.DurationMs {
		pos = *row.DurationMs
	}
	listened := row.Listened != nil && *row.Listened
	switch {
	case in.Listened != nil:
		listened = *in.Listened
	case row.DurationMs != nil && *row.DurationMs > 0 && float64(pos) >= ListenedFraction*float64(*row.DurationMs):
		listened = true
	}
	recorded := s.now()
	if in.RecordedAt != nil && in.RecordedAt.Before(recorded) {
		recorded = *in.RecordedAt
	}
	applied, err := s.q.UpsertEpisodeProgress(ctx, sqlcgen.UpsertEpisodeProgressParams{
		UserID: user, EpisodeID: id, PositionMs: pos, Listened: listened, RecordedAt: recorded})
	if err != nil {
		return wire.PodcastEpisode{}, unavailable(err)
	}
	if applied > 0 && listened {
		if err := s.deleteIfListened(ctx, row.LibraryID, row.PodcastID, id); err != nil {
			s.log.Warn("podcast retention after listening", "episode_id", id, "error", err)
		}
	}
	out, _, err := s.Episode(ctx, user, id)
	return out, err
}

func (s *Service) deleteIfListened(ctx context.Context, lib, podcast, episode uuid.UUID) error {
	p, err := s.q.GetPodcast(ctx, podcast)
	if err != nil || p.RetentionPolicy != "delete_after_listened" {
		return err
	}
	done, err := s.q.EpisodeListenedByAll(ctx, sqlcgen.EpisodeListenedByAllParams{LibraryID: lib, EpisodeID: episode})
	if err != nil || !done {
		return err
	}
	e, err := s.q.GetEpisode(ctx, episode)
	if err != nil || e.DownloadStatus != "downloaded" {
		return err
	}
	dir, err := s.podcastDir(ctx, p)
	if err != nil {
		return err
	}
	return s.removeFile(ctx, dir, e)
}

// ---- scheduling -------------------------------------------------------------

// Tick queues the refreshes that are due and marks downloads abandoned by a crash as failed.
func (s *Service) Tick(ctx context.Context) (int, error) {
	if _, err := s.pool.Exec(ctx, `UPDATE podcast_episodes SET download_status = 'failed',
		download_error = 'The download was interrupted.', updated_at = now()
		WHERE download_status IN ('pending', 'downloading') AND updated_at < $1`, s.now().Add(-stuckAfter)); err != nil {
		return 0, err
	}
	ids, err := s.q.ListDuePodcasts(ctx, sqlcgen.ListDuePodcastsParams{Now: s.now(), MaxRows: 50})
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if err := s.q.WithTx(tx).PostponePodcastRefresh(ctx, sqlcgen.PostponePodcastRefreshParams{ID: id, Until: s.now().Add(claimDuration)}); err != nil {
				return err
			}
			if s.enq == nil {
				return nil
			}
			return s.enq.EnqueuePodcastRefresh(ctx, tx, id)
		})
		if err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// RunRefresh is the refresh worker's entry: a feed failure is recorded on the podcast and retried by the schedule.
func (s *Service) RunRefresh(ctx context.Context, id uuid.UUID) error {
	err := s.Refresh(ctx, id)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if e, ok := apperr.As(err); ok && e.Status != http.StatusServiceUnavailable {
		return nil
	}
	return err
}
