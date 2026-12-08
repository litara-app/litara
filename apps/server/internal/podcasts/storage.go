package podcasts

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/netguard"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// maxScanFiles bounds one storage scan.
const maxScanFiles = 200000

// ScanStorage reconciles a podcast library's folder with its records, as old Litara's "scan" and "import" did together:
// downloaded episodes whose file is gone are marked not downloaded; audio files no record names are linked to the feed
// episode they were downloaded for (old Litara named them after the episode GUID) or recorded as new episodes; folders
// no podcast owns become podcasts with no feed. The caller has checked management rights.
func (s *Service) ScanStorage(ctx context.Context, lib uuid.UUID) (wire.PodcastStorageScan, error) {
	out := wire.PodcastStorageScan{Skipped: []wire.SkippedPodcastFolder{}}
	root, err := s.libraryRoot(ctx, lib)
	if err != nil {
		return out, err
	}
	podcasts, err := s.q.ListPodcastsInLibrary(ctx, lib)
	if err != nil {
		return out, unavailable(err)
	}
	byDir := map[string]sqlcgen.Podcast{}
	for _, p := range podcasts {
		byDir[p.DirName] = p
		// Files recorded but missing.
		eps, err := s.q.ListStoredEpisodes(ctx, p.ID)
		if err != nil {
			return out, unavailable(err)
		}
		for _, e := range eps {
			if e.DownloadStatus != "downloaded" || e.FileName == nil {
				continue
			}
			st, err := os.Stat(filepath.Join(root, p.DirName, *e.FileName))
			if err == nil && st.Mode().IsRegular() && e.FileSize != nil && st.Size() == *e.FileSize {
				continue
			}
			if err := s.q.ClearEpisodeFile(ctx, e.ID); err != nil {
				return out, unavailable(err)
			}
			out.MissingEpisodes++
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		s.log.Warn("podcast storage scan: library folder unreadable", "library_id", lib, "root", root, "error", err)
		return out, apperr.New(http.StatusConflict, "podcast_folder_unreadable",
			"The podcast library's folder could not be read. Check that it exists and that the server may read it: "+err.Error())
	}
	files := 0
	for _, dirEntry := range entries {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if !dirEntry.IsDir() || strings.HasPrefix(dirEntry.Name(), ".") {
			continue
		}
		name := dirEntry.Name()
		if !validDirName(name) {
			skip(&out, name, "name")
			continue
		}
		audio, err := audioFiles(filepath.Join(root, name))
		if err != nil {
			out.UnreadableFiles++
			skip(&out, name, "unreadable")
			continue
		}
		p, known := byDir[name]
		if !known {
			if len(audio) == 0 {
				skip(&out, name, "no_audio")
				continue
			}
			p, err = s.insertStoredPodcast(ctx, lib, name)
			if errors.Is(err, errOldDirRule) {
				// A database created before ADR-0143 still holds the slug-only folder rule.
				skip(&out, name, "old_database_rule")
				continue
			}
			if err != nil {
				return out, err
			}
			byDir[name] = p
			out.NewPodcasts++
		}
		if err := s.scanPodcastFolder(ctx, root, p, audio, &out, &files); err != nil {
			return out, err
		}
	}
	return out, nil
}

// maxSkippedListed bounds the skipped folders a scan names; SkippedFolders still counts them all.
const maxSkippedListed = 100

func skip(out *wire.PodcastStorageScan, name, reason string) {
	out.SkippedFolders++
	if len(out.Skipped) < maxSkippedListed {
		out.Skipped = append(out.Skipped, wire.SkippedPodcastFolder{Name: name, Reason: reason})
	}
}

type storedFile struct {
	name string
	size int64
}

func audioFiles(dir string) ([]storedFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []storedFile
	for _, e := range entries {
		// PostgreSQL text must be UTF-8; a name in another encoding (common on older shares) cannot be stored.
		if !e.Type().IsRegular() || !safeName(e.Name()) || !utf8.ValidString(e.Name()) {
			continue
		}
		if _, ok := AudioMIME(e.Name()); !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, storedFile{name: e.Name(), size: info.Size()})
	}
	return out, nil
}

// titleFromName turns old Litara's dashed names back into words. A folder name that already reads as a title (it has a
// space or a capital letter) is kept as it is.
func titleFromName(name string) string {
	if strings.ContainsRune(name, ' ') || strings.ToLower(name) != name {
		return clip(strings.TrimSpace(name), maxTitle)
	}
	words := strings.Fields(strings.ReplaceAll(strings.ReplaceAll(name, "-", " "), "_", " "))
	for i, w := range words {
		r, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[size:]
	}
	if len(words) == 0 {
		return name
	}
	return clip(strings.Join(words, " "), maxTitle)
}

// errOldDirRule is a podcast folder name refused by the slug-only check of a database created before ADR-0143.
var errOldDirRule = errors.New("podcast folder name refused by the old database rule")

func (s *Service) insertStoredPodcast(ctx context.Context, lib uuid.UUID, dir string) (sqlcgen.Podcast, error) {
	p, err := s.q.InsertPodcast(ctx, sqlcgen.InsertPodcastParams{ID: uuid.New(), LibraryID: lib, Title: titleFromName(dir), DirName: dir})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23514" && pe.ConstraintName == "podcasts_dir_name_check" {
		return p, errOldDirRule
	}
	return p, unavailable(err)
}

func (s *Service) scanPodcastFolder(ctx context.Context, root string, p sqlcgen.Podcast, audio []storedFile, out *wire.PodcastStorageScan, files *int) error {
	eps, err := s.q.ListEpisodesByNewest(ctx, p.ID)
	if err != nil {
		return unavailable(err)
	}
	byFile := map[string]sqlcgen.PodcastEpisode{}
	byBase := map[string]sqlcgen.PodcastEpisode{}
	for _, e := range eps {
		if e.FileName != nil {
			byFile[*e.FileName] = e
		} else if e.DownloadStatus == "not_downloaded" || e.DownloadStatus == "failed" {
			byBase[EpisodeFileBase(e.Guid)] = e
		}
	}
	var rest []storedFile
	for _, f := range audio {
		if *files >= maxScanFiles {
			break
		}
		*files++
		name, size := f.name, f.size
		mime, _ := AudioMIME(name)
		cv := uuid.NullUUID{UUID: uuid.New(), Valid: true}
		if e, ok := byFile[name]; ok {
			if e.DownloadStatus == "downloaded" && e.FileSize != nil && *e.FileSize == size {
				out.AlreadyCataloged++
				continue
			}
			if _, err := s.q.MarkEpisodeDownloaded(ctx, sqlcgen.MarkEpisodeDownloadedParams{ID: e.ID, FileName: &name, FileSize: &size, Mime: &mime, ContentVersion: cv}); err != nil {
				return unavailable(err)
			}
			out.LinkedEpisodes++
			continue
		}
		base := strings.TrimSuffix(name, filepath.Ext(name))
		if e, ok := byBase[base]; ok {
			delete(byBase, base)
			if _, err := s.q.MarkEpisodeDownloaded(ctx, sqlcgen.MarkEpisodeDownloadedParams{ID: e.ID, FileName: &name, FileSize: &size, Mime: &mime, ContentVersion: cv}); err != nil {
				return unavailable(err)
			}
			out.LinkedEpisodes++
			continue
		}
		rest = append(rest, f)
	}
	// Files no GUID name matched: match them to the remaining feed episodes by title (ADR-0143).
	var bases []string
	var cands []matchCandidate
	var candEps []sqlcgen.PodcastEpisode
	for _, f := range rest {
		bases = append(bases, strings.TrimSuffix(f.name, filepath.Ext(f.name)))
	}
	for _, e := range eps { // newest first, so the order is stable
		if b, ok := byBase[EpisodeFileBase(e.Guid)]; ok && b.ID == e.ID {
			cands = append(cands, matchCandidate{Title: e.Title}) // GUID names were tried above
			candEps = append(candEps, e)
		}
	}
	matched := matchFiles(bases, cands)
	for i, f := range rest {
		name, size := f.name, f.size
		mime, _ := AudioMIME(name)
		cv := uuid.NullUUID{UUID: uuid.New(), Valid: true}
		if c, ok := matched[i]; ok {
			if _, err := s.q.MarkEpisodeDownloaded(ctx, sqlcgen.MarkEpisodeDownloadedParams{ID: candEps[c].ID, FileName: &name, FileSize: &size, Mime: &mime, ContentVersion: cv}); err != nil {
				return unavailable(err)
			}
			out.LinkedEpisodes++
			continue
		}
		title := titleFromName(bases[i])
		if _, err := s.q.InsertStoredEpisode(ctx, sqlcgen.InsertStoredEpisodeParams{PodcastID: p.ID, Guid: "local-" + name, Title: title,
			FileName: &name, FileSize: &size, Mime: &mime, ContentVersion: cv}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				out.AlreadyCataloged++
				continue
			}
			return unavailable(err)
		}
		out.NewEpisodes++
	}
	return nil
}

// ---- OPML -------------------------------------------------------------------

// ImportOPML subscribes a podcast library to every feed an OPML file lists that it does not have. New subscriptions
// are refreshed by the scheduler shortly after, so a long list returns at once.
func (s *Service) ImportOPML(ctx context.Context, user, lib uuid.UUID, data []byte) (wire.OPMLImportResult, error) {
	out := wire.OPMLImportResult{Failed: []wire.OPMLImportFailure{}}
	if err := s.granted(ctx, user, lib); err != nil {
		return out, err
	}
	if _, err := s.libraryRoot(ctx, lib); err != nil {
		return out, err
	}
	feeds, err := ParseOPML(data)
	if err != nil {
		return out, apperr.Validation(err.Error())
	}
	for _, f := range feeds {
		if _, err := netguard.Parse(f.URL); err != nil {
			out.Failed = append(out.Failed, wire.OPMLImportFailure{URL: f.URL, Reason: "Not a public http or https address."})
			continue
		}
		url := f.URL
		existing, err := s.q.GetPodcastByFeed(ctx, sqlcgen.GetPodcastByFeedParams{LibraryID: lib, FeedUrl: &url})
		if err == nil {
			if existing.Subscribed {
				out.AlreadySubscribed++
				continue
			}
			now := s.now()
			if _, err := s.q.SetPodcastSubscribed(ctx, sqlcgen.SetPodcastSubscribedParams{ID: existing.ID, Subscribed: true, NextRefreshAt: &now}); err != nil {
				return out, unavailable(err)
			}
			out.Subscribed++
			continue
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return out, unavailable(err)
		}
		title := f.Title
		if title == "" {
			title = url
		}
		if _, err := s.insertPodcast(ctx, lib, &url, title, user, Feed{}); err != nil {
			if errors.Is(err, errAlreadySubscribed) {
				out.AlreadySubscribed++
				continue
			}
			return out, err
		}
		out.Subscribed++
	}
	return out, nil
}

// ExportOPML lists a library's subscriptions as OPML.
func (s *Service) ExportOPML(ctx context.Context, user, lib uuid.UUID, libraryName string) ([]byte, error) {
	if err := s.granted(ctx, user, lib); err != nil {
		return nil, err
	}
	ps, err := s.q.ListPodcastsInLibrary(ctx, lib)
	if err != nil {
		return nil, unavailable(err)
	}
	var subs []OPMLSubscription
	for _, p := range ps {
		if !p.Subscribed || p.FeedUrl == nil {
			continue
		}
		site := ""
		if p.WebsiteUrl != nil {
			site = *p.WebsiteUrl
		}
		subs = append(subs, OPMLSubscription{Title: p.Title, FeedURL: *p.FeedUrl, Website: site})
	}
	return WriteOPML(libraryName+" podcasts", subs, s.now()), nil
}
