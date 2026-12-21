// Command server runs the Litara backend: HTTP operational endpoints plus
// bounded durable inspection workers. It applies pending database migrations
// at startup (ADR-0130); `ctl migrate up|status` remains for manual use.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/accounts"
	"github.com/deranjer/ebooker/apps/server/internal/agents"
	"github.com/deranjer/ebooker/apps/server/internal/app"
	"github.com/deranjer/ebooker/apps/server/internal/bookdrop"
	"github.com/deranjer/ebooker/apps/server/internal/catalog"
	"github.com/deranjer/ebooker/apps/server/internal/config"
	"github.com/deranjer/ebooker/apps/server/internal/covers"
	"github.com/deranjer/ebooker/apps/server/internal/db"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/delivery"
	"github.com/deranjer/ebooker/apps/server/internal/dropmatch"
	"github.com/deranjer/ebooker/apps/server/internal/hardcover"
	"github.com/deranjer/ebooker/apps/server/internal/httpapi"
	"github.com/deranjer/ebooker/apps/server/internal/importer"
	"github.com/deranjer/ebooker/apps/server/internal/ingest"
	"github.com/deranjer/ebooker/apps/server/internal/inspect"
	"github.com/deranjer/ebooker/apps/server/internal/integrations"
	"github.com/deranjer/ebooker/apps/server/internal/jobs"
	"github.com/deranjer/ebooker/apps/server/internal/koreader"
	"github.com/deranjer/ebooker/apps/server/internal/library"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/metascan"
	"github.com/deranjer/ebooker/apps/server/internal/netguard"
	"github.com/deranjer/ebooker/apps/server/internal/notices"
	"github.com/deranjer/ebooker/apps/server/internal/podcasts"
	"github.com/deranjer/ebooker/apps/server/internal/progress"
	"github.com/deranjer/ebooker/apps/server/internal/readercopy"
	"github.com/deranjer/ebooker/apps/server/internal/reading"
	"github.com/deranjer/ebooker/apps/server/internal/schedule"
	"github.com/deranjer/ebooker/apps/server/internal/storage"
	"github.com/deranjer/ebooker/apps/server/internal/updates"
	"github.com/deranjer/ebooker/apps/server/internal/watch"
	"github.com/deranjer/ebooker/apps/server/internal/webreader"
	"github.com/deranjer/ebooker/apps/server/internal/webui"
	"github.com/deranjer/ebooker/apps/server/internal/writeback"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

// version is the release version. release-please rewrites the next line in each release PR (ADR-0147); do not edit it
// by hand.
var version = "2.10.0" // x-release-please-version

// build is set at image build time for builds that are not a release (for example "edge.<commit>"), so that an edge
// image does not claim to be the release it was built after.
var build = ""

// appVersion is the version the server reports: the release version, plus "+<build>" for a non-release build.
func appVersion() string {
	if build == "" {
		return version
	}
	return version + "+" + build
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	// Local settings and provider tokens may live in a Git-ignored .env file; the real environment always wins.
	envFile := ".env"
	if v := strings.TrimSpace(os.Getenv(config.EnvFileVariable)); v != "" {
		envFile = v
	}
	loaded, err := config.LoadEnvFile(envFile)
	if err != nil {
		return fmt.Errorf("reading %s: %w", envFile, err)
	}
	if len(loaded) > 0 {
		fmt.Fprintf(os.Stderr, "read %d setting(s) from %s: %s\n", len(loaded), envFile, strings.Join(loaded, ", "))
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	insp := app.NewInspector(cfg)
	if v, err := insp.Version(ctx); err != nil {
		// Not fatal: readiness reports the tool as unavailable and jobs retry.
		log.Warn("ffprobe not usable at startup", "path", cfg.FFprobePath, "error", err)
	} else {
		log.Info("ffprobe available", "version", v)
	}

	// Bring the schema up to date before anything uses it (ADR-0130), then refuse
	// to start workers against a schema this binary still cannot use.
	applied, err := db.MigrateUp(ctx, pool)
	if err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	if len(applied) > 0 {
		log.Info("database migrations applied", "versions", applied)
	}
	st, err := db.CheckSchema(ctx, pool)
	if err != nil {
		return fmt.Errorf("check schema: %w", err)
	}
	if !st.Ready() {
		return fmt.Errorf("database schema is not current after migrating (application %d/%d, river ok=%v)",
			st.AppVersion, st.AppTarget, st.RiverOK)
	}

	// Library roots are validated by the scanner itself, so its inspector is not
	// restricted to the legacy single media root.
	scanInsp := inspect.New(inspect.Config{ProbePath: cfg.FFprobePath, Timeout: cfg.InspectTimeout, MaxOutputBytes: cfg.MaxProbeOutput})
	apiCfg := httpapi.APIConfig{PublicPrefix: cfg.PublicPrefix, AllowedOrigins: cfg.AllowedOrigins, DevInsecureHTTP: cfg.DevInsecureHTTP, MediaRoot: cfg.MediaRoot, ExtraMediaRoots: cfg.ExtraMediaRoots, PublicOrigin: cfg.PublicOrigin, SetupPassword: cfg.SetupPassword}
	cat := catalog.New(pool, apiCfg.APIBase())
	rd := reading.New(pool, cat, nil)
	// Author merges made before ADR-0186 only grouped names; give their books the merged name once.
	if n, err := rd.RewriteEarlierAuthorMerges(ctx); err != nil {
		log.Warn("rewriting books of earlier author merges failed; will retry at next start", "error", err)
	} else if n > 0 {
		log.Info("books of earlier author merges renamed", "titles", n)
	}
	wopts := app.WorkerOptionsFrom(cfg)
	wopts.Extractor = rd
	wopts.PaperImports = rd
	scanner := &ingest.Scanner{Pool: pool, Inspector: scanInsp, Log: log}
	imp := &importer.Service{Pool: pool, Inspector: scanInsp}
	wopts.Scanner, wopts.Importer, wopts.ScanWorkers = scanner, imp, cfg.ScanWorkers
	wopts.SeriesChecks = rd
	wopts.KOReaderDigests = &koreader.Indexer{Pool: pool, MediaRoots: cfg.MediaRoots(), Log: log}
	smtpKeys, err := delivery.ParseKeyRing(cfg.SMTPKeys, cfg.SMTPActiveKey)
	if err != nil {
		return fmt.Errorf("LITARA_SMTP_KEYS: %w", err)
	}
	if cfg.SMTPAllowLocalTest {
		log.Warn("LITARA_SMTP_ALLOW_LOCAL_TEST=1: plaintext SMTP to loopback is allowed; development use only")
	}
	podcastSvc := podcasts.New(podcasts.Options{Pool: pool, MediaRoots: cfg.MediaRoots(), Log: log})
	wopts.Podcasts = podcastSvc
	deliverySched := &jobs.RiverDeliveryScheduler{}
	gate := &deliveryGate{ready: make(chan struct{})}
	wopts.Delivery = gate
	// The scan's sources are filled in below; no scan can be requested before the server listens.
	metaSched := &jobs.RiverMetadataScheduler{}
	metaScan := &metascan.Service{Pool: pool, Reading: rd, Sched: metaSched, Log: log}
	metaReady := &metadataGate{ready: make(chan struct{}), svc: metaScan}
	wopts.MetadataScans = metaReady
	// The Hardcover push (ADR-0170) needs the secret key, read below; until then its runs do nothing.
	var hardcoverPush hardcoverGate
	if cfg.HardcoverClientID != "" {
		wopts.HardcoverPush = &hardcoverPush
	}
	// Book drop matches wait for the scan that catalogs their files (ADR-0161); the service is ready once the online
	// sources are, below.
	var drops atomic.Pointer[dropmatch.Service]
	wopts.AfterScan = func(ctx context.Context, library uuid.UUID) {
		if d := drops.Load(); d != nil {
			if n, err := d.ApplyPending(ctx, library); err != nil {
				log.Warn("book drop matches not applied", "library_id", library, "error", err)
			} else if n > 0 {
				log.Info("book drop matches applied", "library_id", library, "books", n)
			}
		}
	}
	// Scheduled jobs record their runs for Upkeep > Schedule (ADR-0165).
	sched := schedule.New(pool, log)
	if err := sched.Reset(ctx); err != nil {
		log.Warn("scheduled job history is unavailable", "error", err)
	}
	wopts.Schedule = sched
	client, err := app.NewWorkerClient(pool, insp, wopts, log)
	if err != nil {
		return err
	}
	var running atomic.Bool
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start workers: %w", err)
	}
	podcastSvc.SetEnqueuer(jobs.PodcastEnqueuer{Client: func() *river.Client[pgx.Tx] { return client }})
	running.Store(true)
	log.Info("workers started", "inspect_workers", cfg.InspectWorkers)
	if cfg.SecretKey == "" {
		return fmt.Errorf("LITARA_SECRET_KEY is required (generate one with `ctl gen-key`)")
	}
	key, err := accounts.ParseKey(cfg.SecretKey)
	if err != nil {
		return fmt.Errorf("LITARA_SECRET_KEY: %w", err)
	}
	if len(cfg.RetiredReaderVars) > 0 {
		log.Warn("ignoring retired settings: the web reader is now served from the application's own address (ADR-0131); remove them, and the reader hostname and its proxy route",
			"variables", strings.Join(cfg.RetiredReaderVars, ", "))
	}
	webReader := webreader.New(pool, cfg.WebReader)
	if !cfg.WebReader {
		log.Info("LITARA_WEB_READER=off: the in-browser ebook and PDF reader is off and administrators cannot turn it on")
	}
	for _, name := range cfg.RetiredKeyVars {
		log.Warn("ignoring a retired setting: provider keys are now entered in the web interface (Admin > Metadata)", "variable", name)
	}
	providerKeys, err := metadata.NewKeyStore(pool, key)
	if err != nil {
		return err
	}
	if bad, err := providerKeys.Load(ctx); err != nil {
		return fmt.Errorf("load provider keys: %w", err)
	} else if len(bad) > 0 {
		log.Warn("some provider keys cannot be read with the current LITARA_SECRET_KEY; enter them again", "providers", bad)
	}
	hardcoverSvc, err := hardcover.New(pool, key, cfg.HardcoverClientID)
	if err != nil {
		return err
	}
	hardcoverSvc.Log = log
	hardcoverPush.svc.Store(hardcoverSvc)
	meta := metadata.New(pool)
	enricher := &metadata.Enricher{Service: meta, Providers: metadata.NewProvidersWithKeys(cfg.OpenLibraryContact, providerKeys.Keys),
		CacheTTL: time.Duration(cfg.ProviderSearchCacheMinutes) * time.Minute}
	metaScan.Enricher, metaSched.Client = enricher, client
	dropFolder := &bookdrop.Service{Root: cfg.BookDropPath}
	dropMatch := &dropmatch.Service{Pool: pool, Drop: dropFolder, Enricher: enricher, Reading: rd, Inspector: scanInsp, Log: log}
	drops.Store(dropMatch)
	close(metaReady.ready)
	metadata.ConfigureGoodreads(enricher.Providers, "", cfg.GoodreadsEndpoint)
	coverService := covers.New(pool, cfg.MediaRoots(), covers.NewFetcher(false), covers.NewSearcher())
	noticeSvc := notices.New(pool)
	rd.EnableOnline(&reading.Online{Providers: reading.PeopleProviders(enricher.Providers), Image: coverService.Preview, CacheTTL: enricher.CacheTTL,
		Notify: func(ctx context.Context, user uuid.UUID, title, detail string) error {
			_, err := noticeSvc.Add(ctx, user, "info", title, detail, notices.SourceSystem)
			return err
		}})
	// Only writers with retained fidelity evidence are built in (ADR-0052). A writer stays disabled until an
	// operator records its evidence with `ctl writers enable`.
	wb := &writeback.Service{Pool: pool, Inspector: scanInsp, Scanner: scanner, Metadata: meta,
		Writers: writeback.BuiltInWriters()}
	if done, gone, err := wb.Recover(ctx); err != nil {
		log.Warn("write-back recovery failed", "error", err)
	} else if done+gone > 0 {
		log.Info("write-back recovery", "completed", done, "abandoned", gone)
	}
	jobsEnq := jobs.RiverEnqueuer{Client: client, MaxAttempts: 3}
	if cfg.BookDropPath != "" {
		log.Info("book drop folder", "path", cfg.BookDropPath)
		// Uploads are read to the temporary folder first; on a read-only root (the shipped compose file) use the drop.
		if dir, err := bookdrop.SpoolDir(cfg.BookDropPath); err != nil {
			log.Warn("the temporary folder is not writable and neither is the book drop, so uploads will fail", "tmp", os.TempDir(), "error", err)
		} else if dir != "" {
			log.Info("the temporary folder is not writable; book drop uploads are read into the drop folder", "tmp", os.TempDir(), "spool", dir)
			_ = os.Setenv("TMPDIR", dir)
		}
	}
	if cfg.Watch {
		w := &watch.Watcher{Log: log,
			List: func(ctx context.Context) ([]watch.Target, error) {
				rows, err := sqlcgen.New(pool).ListWatchRoots(ctx)
				out := make([]watch.Target, 0, len(rows))
				for _, r := range rows {
					out = append(out, watch.Target{Library: r.LibraryID, Root: r.RootPath, Follow: r.FollowSymlinks})
				}
				return out, err
			},
			Fire: func(ctx context.Context, lib uuid.UUID) error { return jobs.WatchScan(ctx, pool, jobsEnq, client, lib) },
		}
		go w.Run(ctx)
	} else {
		log.Info("LITARA_WATCH=off: library folders are not watched; changes appear at the next scheduled scan")
	}
	// The cache folder (ADR-0166): LITARA_CACHE_DIR, else the user's cache folder, else one in the temporary folder.
	cache := storage.ResolveCache(cfg.CacheDir, os.UserCacheDir, os.TempDir())
	switch cache.State {
	case storage.StateOK:
		log.Info("cache folder", "path", cache.Dir)
	case storage.StateFallback:
		log.Warn("cache folder: "+cache.Message, "path", cache.Dir)
	default:
		log.Error("cache folder: " + cache.Message)
	}
	if st, msg := storage.Probe(os.TempDir(), false); st != storage.StateOK {
		log.Error("temporary folder: "+msg+" Uploads to the book drop fail; set TMPDIR to a writable folder.", "path", os.TempDir())
	}
	var readerCopies *readercopy.Service
	if cache.Dir != "" {
		rd.EnableComics(reading.ComicOptions{MediaRoots: cfg.MediaRoots(), CacheDir: cache.Dir, Enqueuer: jobsEnq})
		readerCopies = readercopy.NewService(cache.Dir)
	}
	if cfg.DevInsecureHTTP {
		log.Warn("LITARA_DEV_INSECURE_HTTP=1: browser cookies are not Secure; development use only")
	}
	acc := accounts.New(accounts.Options{Pool: pool, SecretKey: key,
		Argon: accounts.ArgonParams{MemoryKiB: cfg.ArgonMemoryKiB, Time: cfg.ArgonTime, Threads: cfg.ArgonThreads}})
	argon := accounts.ArgonParams{MemoryKiB: cfg.ArgonMemoryKiB, Time: cfg.ArgonTime, Threads: cfg.ArgonThreads}
	integ := integrations.New(integrations.Options{Pool: pool, Argon: argon, FingerprintKey: integrations.DeriveFingerprintKey(key)})
	deliverySvc := delivery.New(delivery.Options{Pool: pool, Keys: smtpKeys, Net: delivery.NetPolicy{AllowLocalTest: cfg.SMTPAllowLocalTest},
		Catalog: cat, Integrations: integ, Sched: deliverySched, MediaRoots: cfg.MediaRoots()})
	deliverySched.Client = client
	gate.svc = deliverySvc
	close(gate.ready)
	// Clear protected refresh responses once their 60-second recovery window ends.
	go sched.Loop(ctx, schedule.Job{Key: "refresh_cleanup", Name: "Sign-in refresh cleanup", Group: schedule.GroupHousekeeping,
		Every: 10 * time.Second, NoRunNow: true,
		Description: "Clears used sign-in refresh answers once their 60-second recovery window ends."}, false,
		func(ctx context.Context) error { _, err := acc.PurgeExpiredExchanges(ctx); return err })
	agentSvc := agents.New(agents.Options{Pool: pool, PublicOrigin: apiCfg.PublicOrigin, PublicPrefix: apiCfg.PublicPrefix, Log: log})
	// Agent access (ADR-0149): drop audit rows past 90 days and expired codes and tokens, daily.
	go sched.Loop(ctx, schedule.Job{Key: "agent_cleanup", Name: "Agent activity cleanup", Group: schedule.GroupHousekeeping,
		Every: 24 * time.Hour, Description: "Drops agent activity older than 90 days, and expired agent sign-in codes and tokens."}, true,
		agentSvc.Prune)
	// The update check (ADR-0171): once a day, and at start, ask GitHub for the newest Litara release.
	updateSvc := &updates.Service{Pool: pool, Current: appVersion(), Checker: updates.Checker{
		Client: netguard.NewClient(netguard.Options{Timeout: 20 * time.Second, DialTimeout: 10 * time.Second, HeaderTimeout: 15 * time.Second, MaxRedirects: 3})}}
	go sched.Loop(ctx, schedule.Job{Key: "update_check", Name: "Update check", Group: schedule.GroupOnline, Every: updates.Every,
		Description: "Asks GitHub whether a newer Litara release is out (off when Setup > About turns it off)."}, true,
		updateSvc.Check)
	srv := &http.Server{
		Addr: cfg.HTTPAddr, ReadHeaderTimeout: 10 * time.Second,
		Handler: httpapi.New(httpapi.Deps{Web: appHandler(cfg, webReader), Pool: pool, Prober: insp, Workers: running.Load, Version: appVersion(),
			API: &httpapi.APIDeps{Accounts: acc, Catalog: cat, Progress: progress.New(pool, cat, nil), Reading: rd, Library: library.New(pool), Config: apiCfg, Log: log,
				Pool: pool, Jobs: jobsEnq, Scanner: scanner, Metadata: meta, Enricher: enricher, MetaScan: metaScan, Importer: imp, BookDrop: dropFolder, DropMatch: dropMatch, Writeback: wb, Covers: coverService, Notices: notices.New(pool), Integrations: integ, Delivery: deliverySvc, KOReader: koreader.New(pool, cat, nil), Podcasts: podcastSvc, ProviderKeys: providerKeys, Hardcover: hardcoverSvc,
				WebReader: webReader, ReaderCopies: readerCopies, Cache: cache, Agents: agentSvc, Schedule: sched, Updates: updateSvc}}),
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("http listening", "addr", cfg.HTTPAddr)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
	case <-ctx.Done():
		log.Info("shutdown requested")
	}

	// Graceful shutdown: stop accepting HTTP, then let in-flight jobs finish
	// within the timeout; anything unfinished is re-queued by the worker or
	// rescued by River after restart.
	running.Store(false)
	sctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	_ = srv.Shutdown(sctx)
	if err := client.Stop(sctx); err != nil {
		log.Warn("workers did not stop cleanly; hard-stopping", "error", err)
		_ = client.StopAndCancel(context.Background())
	}
	log.Info("shutdown complete")
	return nil
}

// appHandler serves the built web app, and the reader under /reader/ while it is on (ADR-0131), when
// LITARA_WEB_DIR is configured.
func appHandler(cfg *config.Config, wr *webreader.Service) http.Handler {
	if cfg.WebDir == "" {
		return nil
	}
	return webui.App(os.DirFS(cfg.WebDir), webui.Options{ReaderEnabled: func(r *http.Request) bool { return wr.Enabled(r.Context()) }})
}

// deliveryGate lets the worker client start before the delivery service exists:
// a job that fires early waits until the service is ready (or shutdown).
type deliveryGate struct {
	ready chan struct{}
	svc   *delivery.Service
}

// Recover lets the periodic recovery sweep run through the gate (the worker wiring looks for this method).
func (g *deliveryGate) Recover(ctx context.Context, limit int) (int, error) {
	select {
	case <-g.ready:
		return g.svc.Recover(ctx, limit)
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

var _ jobs.DeliveryRecoverer = (*deliveryGate)(nil)

func (g *deliveryGate) Process(ctx context.Context, id uuid.UUID) error {
	select {
	case <-g.ready:
		return g.svc.Process(ctx, id)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// metadataGate holds a metadata scan job left from an earlier run until its sources are configured.
type metadataGate struct {
	ready chan struct{}
	svc   *metascan.Service
}

func (g *metadataGate) Step(ctx context.Context, id uuid.UUID) (bool, error) {
	select {
	case <-g.ready:
		return g.svc.Step(ctx, id)
	case <-ctx.Done():
		return true, ctx.Err()
	}
}

// hardcoverGate runs the Hardcover push once the service exists (it needs the secret key, read after the workers start).
type hardcoverGate struct {
	svc atomic.Pointer[hardcover.Service]
}

func (g *hardcoverGate) RunHardcoverPush(ctx context.Context) (int, error) {
	if s := g.svc.Load(); s != nil {
		return s.RunHardcoverPush(ctx)
	}
	return 0, nil
}
