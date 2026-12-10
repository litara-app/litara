// Package config loads typed, validated configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/deranjer/ebooker/apps/server/internal/media"
)

// Config is the complete runtime configuration. It deliberately has no
// String method that prints the database URL, because that contains a password.
type Config struct {
	DatabaseURL string
	HTTPAddr    string
	LogLevel    slog.Level

	FFprobePath string
	FFmpegPath  string
	// MediaRoot restricts which files may be inspected and served. Empty means
	// any absolute local path (development only).
	MediaRoot string
	// ExtraMediaRoots are further folders allowed alongside MediaRoot, such as a
	// managed-library volume (ADR-0120).
	ExtraMediaRoots []string

	InspectWorkers     int
	InspectTimeout     time.Duration
	InspectMaxAttempts int
	MaxProbeOutput     int
	// RescueStuckAfter is how long a job may stay "running" before River
	// reclaims it (covers a crashed process).
	RescueStuckAfter time.Duration
	ShutdownTimeout  time.Duration

	// SetupPassword lets the web app create the first administrator (ADR-0119). Empty keeps web setup off. It is never
	// logged or returned.
	SetupPassword string
	// SecretKey (base64, 32 bytes) protects the 60-second recoverable refresh
	// response. Required by the server, not by migrations.
	SecretKey string
	// PublicPrefix is the reverse-proxy mount prefix, for example /litara.
	PublicPrefix string
	// AllowedOrigins are extra exact browser origins for cookie sessions.
	AllowedOrigins []string
	// DevInsecureHTTP is the explicit development-only plain-HTTP cookie mode.
	DevInsecureHTTP bool
	// Argon2id work factors for password hashing.
	ArgonMemoryKiB     uint32
	ArgonTime          uint32
	ArgonThreads       uint8
	OpenLibraryContact string
	// HardcoverClientID is the public id of the Hardcover app people sign in through (ADR-0169). It defaults to Litara's
	// own app; "off" turns Hardcover sign-in off.
	HardcoverClientID string
	// GoodreadsEndpoint replaces the built-in Goodreads GraphQL address when Goodreads moves it (ADR-0115). Empty keeps
	// the built-in one.
	GoodreadsEndpoint string
	// RetiredKeyVars names provider-key variables that are still set although keys are now entered in the web
	// interface (ADR-0132). Their values are never read or kept.
	RetiredKeyVars []string
	// ProviderSearchCacheMinutes is how long provider search results are kept in memory (0 turns the cache off).
	ProviderSearchCacheMinutes int
	// BookDropPath is the book drop folder (ADR-0140); empty means no book drop.
	BookDropPath string
	// Watch follows library folders and scans soon after a change (ADR-0050). On unless WATCH=off.
	Watch bool
	// ScanWorkers bounds concurrent library scans.
	ScanWorkers int
	// WebDir is a built web application directory served by the Go process.
	// Empty disables static serving.
	WebDir string
	// CacheDir holds regenerable derived files such as extracted comic pages. It
	// must not be inside a library root. Empty selects the OS user cache directory.
	CacheDir string
	// PublicOrigin is the browser-visible origin of the application (https://host). OPDS links need it. The reader is
	// served from this same origin (ADR-0131).
	PublicOrigin string
	// WebReader is the operator's ceiling for the in-browser ebook/PDF reader (LITARA_WEB_READER=on|off, ADR-0131).
	// When false the administrator setting cannot turn the reader on.
	WebReader bool
	// RetiredReaderVars names settings of the removed separate reader origin (ADR-0071) that are still set. They
	// are ignored; the server logs one warning naming them.
	RetiredReaderVars []string
	// SMTPKeys is the operator key ring for stored SMTP passwords ("id:base64key,..."; each key 32 bytes)
	// and SMTPActiveKey names the key that seals new secrets. Both are independent of every login secret.
	SMTPKeys      string
	SMTPActiveKey string
	// SMTPAllowLocalTest enables plaintext SMTP to a loopback sink. Development and tests only.
	SMTPAllowLocalTest bool
}

const prefix = "LITARA_"

// ToolPaths returns the configured ffprobe and ffmpeg paths without requiring
// the rest of the configuration (used by `ctl tools`).
func ToolPaths() (ffprobe, ffmpeg string) {
	ffprobe, ffmpeg = "ffprobe", "ffmpeg"
	if v := strings.TrimSpace(os.Getenv(prefix + "FFPROBE_PATH")); v != "" {
		ffprobe = v
	}
	if v := strings.TrimSpace(os.Getenv(prefix + "FFMPEG_PATH")); v != "" {
		ffmpeg = v
	}
	return ffprobe, ffmpeg
}

// MediaRoots are the folders the server may read originals from (ADR-0120).
func (c *Config) MediaRoots() media.Roots { return media.NewRoots(c.MediaRoot, c.ExtraMediaRoots...) }

// Load reads configuration from the process environment.
func Load() (*Config, error) { return loadFrom(os.LookupEnv) }

func loadFrom(lookup func(string) (string, bool)) (*Config, error) {
	var errs []error
	get := func(key, def string) string {
		if v, ok := lookup(prefix + key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return def
	}
	getInt := func(key string, def int) int {
		v := get(key, "")
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s%s must be an integer, got %q", prefix, key, v))
			return def
		}
		return n
	}
	getDur := func(key string, def time.Duration) time.Duration {
		v := get(key, "")
		if v == "" {
			return def
		}
		d, err := time.ParseDuration(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s%s must be a duration such as 30s, got %q", prefix, key, v))
			return def
		}
		return d
	}

	c := &Config{
		DatabaseURL:                get("DATABASE_URL", ""),
		HTTPAddr:                   get("HTTP_ADDR", "127.0.0.1:8080"),
		FFprobePath:                get("FFPROBE_PATH", "ffprobe"),
		FFmpegPath:                 get("FFMPEG_PATH", "ffmpeg"),
		MediaRoot:                  get("MEDIA_ROOT", ""),
		InspectWorkers:             getInt("INSPECT_WORKERS", 2),
		InspectTimeout:             getDur("INSPECT_TIMEOUT", 60*time.Second),
		InspectMaxAttempts:         getInt("INSPECT_MAX_ATTEMPTS", 4),
		MaxProbeOutput:             getInt("MAX_PROBE_OUTPUT_BYTES", 8<<20),
		RescueStuckAfter:           getDur("RESCUE_STUCK_AFTER", 5*time.Minute),
		ShutdownTimeout:            getDur("SHUTDOWN_TIMEOUT", 30*time.Second),
		SetupPassword:              get("SETUP_PASSWORD", ""),
		SecretKey:                  get("SECRET_KEY", ""),
		PublicPrefix:               strings.TrimRight(get("PUBLIC_PATH_PREFIX", ""), "/"),
		DevInsecureHTTP:            get("DEV_INSECURE_HTTP", "") == "1",
		ArgonMemoryKiB:             uint32(getInt("ARGON2_MEMORY_KIB", 64*1024)),
		ArgonTime:                  uint32(getInt("ARGON2_TIME", 3)),
		ArgonThreads:               uint8(getInt("ARGON2_THREADS", 2)),
		OpenLibraryContact:         get("OPEN_LIBRARY_CONTACT", ""),
		HardcoverClientID:          hardcoverClientID(get("HARDCOVER_CLIENT_ID", "")),
		GoodreadsEndpoint:          get("GOODREADS_ENDPOINT", ""),
		ProviderSearchCacheMinutes: getInt("PROVIDER_SEARCH_CACHE_MINUTES", 10),
		ScanWorkers:                getInt("SCAN_WORKERS", 2),
		BookDropPath:               strings.TrimSpace(get("BOOK_DROP_PATH", "")),
		WebDir:                     get("WEB_DIR", ""),
		CacheDir:                   get("CACHE_DIR", ""),
		PublicOrigin:               strings.TrimRight(get("PUBLIC_ORIGIN", ""), "/"),
		SMTPKeys:                   get("SMTP_KEYS", ""),
		SMTPActiveKey:              get("SMTP_ACTIVE_KEY", ""),
		SMTPAllowLocalTest:         get("SMTP_ALLOW_LOCAL_TEST", "") == "1",
	}
	for _, o := range strings.Split(get("ALLOWED_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	for _, root := range filepath.SplitList(get("EXTRA_MEDIA_ROOTS", "")) {
		if root = strings.TrimSpace(root); root == "" {
			continue
		}
		if !filepath.IsAbs(root) {
			errs = append(errs, fmt.Errorf("%sEXTRA_MEDIA_ROOTS must list absolute paths, got %q", prefix, root))
		}
		c.ExtraMediaRoots = append(c.ExtraMediaRoots, root)
	}
	if len(c.ExtraMediaRoots) > 0 && c.MediaRoot == "" {
		errs = append(errs, fmt.Errorf("%sEXTRA_MEDIA_ROOTS needs %sMEDIA_ROOT: without it every folder is already allowed", prefix, prefix))
	}
	if contact := c.OpenLibraryContact; contact != "" {
		addr, err := mail.ParseAddress(contact)
		if err != nil || addr.Address != contact || strings.ContainsAny(contact, "\r\n()") || len(contact) > 254 {
			errs = append(errs, fmt.Errorf("%sOPEN_LIBRARY_CONTACT must be a single email address", prefix))
		}
	}
	if n := utf8.RuneCountInString(c.SetupPassword); c.SetupPassword != "" && (n < 12 || len(c.SetupPassword) > 1024) {
		errs = append(errs, fmt.Errorf("%sSETUP_PASSWORD must be 12-1024 characters", prefix))
	}
	if c.ProviderSearchCacheMinutes < 0 || c.ProviderSearchCacheMinutes > 1440 {
		errs = append(errs, fmt.Errorf("%sPROVIDER_SEARCH_CACHE_MINUTES must be from 0 to 1440", prefix))
	}
	if c.BookDropPath != "" && !filepath.IsAbs(c.BookDropPath) {
		errs = append(errs, fmt.Errorf("%sBOOK_DROP_PATH must be an absolute path, got %q", prefix, c.BookDropPath))
	}
	switch v := strings.ToLower(get("WATCH", "on")); v {
	case "on":
		c.Watch = true
	case "off":
	default:
		errs = append(errs, fmt.Errorf("%sWATCH must be on or off, got %q", prefix, v))
	}
	switch v := strings.ToLower(get("WEB_READER", "on")); v {
	case "on":
		c.WebReader = true
	case "off":
	default:
		errs = append(errs, fmt.Errorf("%sWEB_READER must be on or off, got %q", prefix, v))
	}
	for _, name := range []string{"READER_ADDR", "READER_ORIGIN"} {
		if get(name, "") != "" {
			c.RetiredReaderVars = append(c.RetiredReaderVars, prefix+name)
		}
	}
	if o := c.PublicOrigin; o != "" {
		if u, err := url.Parse(o); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
			errs = append(errs, fmt.Errorf("%sPUBLIC_ORIGIN must be a bare http(s) origin such as https://host, got %q", prefix, o))
		}
	}
	for _, name := range []string{"HARDCOVER_TOKEN", "GOOGLE_BOOKS_API_KEY", "GOODREADS_API_KEY"} {
		if get(name, "") != "" {
			c.RetiredKeyVars = append(c.RetiredKeyVars, prefix+name)
		}
	}
	if e := c.GoodreadsEndpoint; e != "" { // the key is sent there, so it must be encrypted
		if u, err := url.Parse(e); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			errs = append(errs, fmt.Errorf("%sGOODREADS_ENDPOINT must be an https:// URL", prefix))
		}
	}
	if c.PublicPrefix != "" && !strings.HasPrefix(c.PublicPrefix, "/") {
		errs = append(errs, fmt.Errorf("%sPUBLIC_PATH_PREFIX must start with /", prefix))
	}
	if c.ArgonMemoryKiB < 8 || c.ArgonTime < 1 || c.ArgonThreads < 1 {
		errs = append(errs, fmt.Errorf("%sARGON2_* values must be positive (memory at least 8 KiB)", prefix))
	}

	if err := c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("%sLOG_LEVEL must be debug, info, warn or error", prefix))
	}
	if c.DatabaseURL == "" {
		errs = append(errs, fmt.Errorf("%sDATABASE_URL is required (for example postgres://user:pass@host:5432/db?sslmode=disable)", prefix))
	} else if u, err := url.Parse(c.DatabaseURL); err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		errs = append(errs, fmt.Errorf("%sDATABASE_URL must be a postgres:// URL", prefix))
	}
	if c.InspectWorkers < 1 || c.InspectWorkers > 64 {
		errs = append(errs, fmt.Errorf("%sINSPECT_WORKERS must be between 1 and 64", prefix))
	}
	if c.InspectMaxAttempts < 1 {
		errs = append(errs, fmt.Errorf("%sINSPECT_MAX_ATTEMPTS must be at least 1", prefix))
	}
	if c.InspectTimeout <= 0 {
		errs = append(errs, fmt.Errorf("%sINSPECT_TIMEOUT must be positive", prefix))
	}
	if c.RescueStuckAfter < c.InspectTimeout+30*time.Second {
		errs = append(errs, fmt.Errorf("%sRESCUE_STUCK_AFTER (%s) must be at least INSPECT_TIMEOUT + 30s so live jobs are never rescued", prefix, c.RescueStuckAfter))
	}
	if c.MaxProbeOutput < 1024 {
		errs = append(errs, fmt.Errorf("%sMAX_PROBE_OUTPUT_BYTES must be at least 1024", prefix))
	}
	return c, errors.Join(errs...)
}

// DefaultHardcoverClientID is Litara's own Hardcover app (ADR-0169). It is a public client id with no secret, so it is
// safe to ship. An operator may set LITARA_HARDCOVER_CLIENT_ID to use their own app, or "off" to hide the feature.
const DefaultHardcoverClientID = "2e7c591b-bd34-40aa-b95d-00363a75b3f4"

func hardcoverClientID(v string) string {
	switch v = strings.TrimSpace(v); {
	case strings.EqualFold(v, "off"):
		return ""
	case v == "":
		return DefaultHardcoverClientID
	}
	return v
}
