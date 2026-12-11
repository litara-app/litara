package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/accounts"
	"github.com/deranjer/ebooker/apps/server/internal/agents"
	"github.com/deranjer/ebooker/apps/server/internal/apicompat"
	"github.com/deranjer/ebooker/apps/server/internal/apperr"
	"github.com/deranjer/ebooker/apps/server/internal/bookdrop"
	"github.com/deranjer/ebooker/apps/server/internal/catalog"
	"github.com/deranjer/ebooker/apps/server/internal/covers"
	"github.com/deranjer/ebooker/apps/server/internal/delivery"
	"github.com/deranjer/ebooker/apps/server/internal/dropmatch"
	"github.com/deranjer/ebooker/apps/server/internal/hardcover"
	"github.com/deranjer/ebooker/apps/server/internal/importer"
	"github.com/deranjer/ebooker/apps/server/internal/ingest"
	"github.com/deranjer/ebooker/apps/server/internal/integrations"
	"github.com/deranjer/ebooker/apps/server/internal/jobs"
	"github.com/deranjer/ebooker/apps/server/internal/koreader"
	"github.com/deranjer/ebooker/apps/server/internal/library"
	"github.com/deranjer/ebooker/apps/server/internal/media"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/metascan"
	"github.com/deranjer/ebooker/apps/server/internal/notices"
	"github.com/deranjer/ebooker/apps/server/internal/podcasts"
	"github.com/deranjer/ebooker/apps/server/internal/progress"
	"github.com/deranjer/ebooker/apps/server/internal/readercopy"
	"github.com/deranjer/ebooker/apps/server/internal/reading"
	"github.com/deranjer/ebooker/apps/server/internal/schedule"
	"github.com/deranjer/ebooker/apps/server/internal/storage"
	"github.com/deranjer/ebooker/apps/server/internal/updates"
	"github.com/deranjer/ebooker/apps/server/internal/webreader"
	"github.com/deranjer/ebooker/apps/server/internal/writeback"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CookieName is the browser session cookie (ADR-0034).
const CookieName = "litara_session"

// APIConfig is the public-contract configuration.
type APIConfig struct {
	// PublicPrefix is the reverse-proxy mount prefix (for example "/litara"); empty when served at the root.
	PublicPrefix string
	// AllowedOrigins lists exact browser origins accepted for cookie sessions in
	// addition to the request's own origin.
	AllowedOrigins []string
	// DevInsecureHTTP is the explicit development-only plain-HTTP mode: the
	// session cookie is not Secure. Never enable it in production.
	DevInsecureHTTP bool
	// MediaRoot and ExtraMediaRoots restrict which locators may be served (ADR-0120).
	MediaRoot       string
	ExtraMediaRoots []string
	// SetupPassword allows first-run setup from the web app (ADR-0119); empty keeps it off. Never logged or returned.
	SetupPassword string
	// PublicOrigin is the configured bare origin (https://host) used for every
	// absolute OPDS link. Request Host/Forwarded headers are never trusted for it.
	PublicOrigin string
}

// MediaRoots are the folders originals may be served from.
func (c APIConfig) MediaRoots() media.Roots { return media.NewRoots(c.MediaRoot, c.ExtraMediaRoots...) }

// APIDeps are the services behind the public contract.
type APIDeps struct {
	Accounts *accounts.Service
	Catalog  *catalog.Service
	Progress *progress.Service
	Reading  *reading.Service
	Library  *library.Service
	// T004 services (nil in contract-only builds such as `ctl openapi`).
	Pool      *pgxpool.Pool
	Jobs      jobs.Enqueuer
	Scanner   *ingest.Scanner
	Metadata  *metadata.Service
	Enricher  *metadata.Enricher
	MetaScan  *metascan.Service // full metadata scans (ADR-0133)
	Importer  *importer.Service
	BookDrop  *bookdrop.Service  // the book drop folder (ADR-0140); nil or unset means none
	DropMatch *dropmatch.Service // book drop search terms and matches (ADR-0161); nil means none
	Writeback *writeback.Service
	Covers    *covers.Service   // title covers (ADR-0086); nil only in contract-only builds
	Notices   *notices.Service  // notification history (ADR-0089)
	Podcasts  *podcasts.Service // podcasts (ADR-0126); nil only in contract-only builds
	// ProviderKeys holds the administrator's online metadata keys (ADR-0132); nil only in contract-only builds.
	ProviderKeys *metadata.KeyStore
	// Hardcover is each person's own Hardcover connection (ADR-0169); nil only in contract-only builds.
	Hardcover *hardcover.Service
	// WebReader is the web reader switch (ADR-0131); nil means always on (contract-only builds and tests).
	WebReader *webreader.Service
	// ReaderCopies makes the neutralized copies the web reader opens (ADR-0131); nil leaves them unavailable.
	ReaderCopies *readercopy.Service
	// Cache is the cache folder chosen at startup and why (ADR-0166); its zero value reports no cache.
	Cache storage.Cache
	// T006 services (nil leaves the T006 management routes unmounted).
	Integrations *integrations.Service
	KOReader     *koreader.Service
	Delivery     *delivery.Service
	// Agents is agent access over MCP (ADR-0149); nil leaves /mcp and the OAuth endpoints unmounted.
	Agents *agents.Service
	// Schedule reports the scheduled jobs (ADR-0165); nil lists none.
	Schedule *schedule.Service
	// Updates is the running version and the update check (ADR-0171); nil reports version "unknown" and no check.
	Updates *updates.Service
	Config  APIConfig
	Log     *slog.Logger
}

// API holds handler state.
type API struct {
	APIDeps
	log  *slog.Logger
	base string // PublicPrefix + /api/v1
}

// APIBase returns the externally visible API base path.
func (c APIConfig) APIBase() string { return strings.TrimRight(c.PublicPrefix, "/") + "/api/v1" }

// RegisterAPI mounts the T003 contract under /api/v1 on mux and returns the Huma API.
func RegisterAPI(mux *http.ServeMux, d APIDeps) huma.API {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	a := &API{APIDeps: d, log: log, base: d.Config.APIBase()}

	state := apicompat.Current()
	cfg := huma.DefaultConfig("Litara API", state.Version)
	cfg.Info.Description = "Litara client API, major version 1 (" + state.Stability + "). Within a major version only additive change is made (ADR-0082): ignore unknown response properties and unknown enum values."
	cfg.OpenAPI.Servers = []*huma.Server{{URL: a.base}}
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearer":         {Type: "http", Scheme: "bearer", BearerFormat: "opaque"},
		"browserSession": {Type: "apiKey", In: "cookie", Name: CookieName},
		"csrf":           {Type: "apiKey", In: "header", Name: "X-CSRF-Token"},
	}
	cfg.CreateHooks = nil // no $schema link headers: bodies match the shared contract exactly
	cfg.Transformers = append(cfg.Transformers, a.stampRequestID)
	api := humago.NewWithPrefix(mux, "/api/v1", cfg)
	reg := api.OpenAPI().Components.Schemas
	reg.Map()["ContentProblem"] = reg.Schema(reflect.TypeFor[ContentProblem](), false, "ContentProblem")
	reg.Map()["IntegrationProblem"] = reg.Schema(reflect.TypeFor[IntegrationProblem](), false, "IntegrationProblem")
	api.UseMiddleware(a.middleware(api))

	a.registerDiscovery(api)
	a.registerAuth(api)
	a.registerSetup(api)
	a.registerAdmin(api)
	a.registerLibraries(api)
	a.registerIngest(api)
	a.registerBookDrop(api)
	a.registerStorage(api)
	a.registerDropMatch(api)
	a.registerRecordings(api)
	a.registerProgress(api)
	a.registerEditions(api)
	a.registerPaper(api)
	a.registerPaperLookup(api)
	a.registerPaperImports(api)
	a.registerReading(api)
	a.registerListening(api)
	a.registerAnnotations(api)
	a.registerAnnotationHub(api)
	a.registerDirectories(api)
	a.registerShelves(api)
	a.registerEditionAdmin(api)
	a.registerDetails(api)
	a.registerComics(api)
	a.registerRepair(api)
	a.registerTools(api)
	a.registerMedia(api)
	a.registerCovers(api)
	a.registerNotifications(api)
	a.registerIntegrations(api)
	a.registerKOReaderManagement(api)
	a.registerDelivery(api)
	a.registerPodcasts(api)
	a.registerProviderKeys(api)
	a.registerWebReader(api)
	a.registerGuideLinks(api)
	a.registerProgressBar(api)
	a.registerUpdates(api)
	a.registerHardcover(api)
	a.registerSchedule(api)
	a.registerMetadataSettings(api)
	a.registerAgents(api)
	a.registerAttentionRecommendations(api)
	return api
}

// stampRequestID fills requestId on Huma-generated problems (validation etc.).
func (a *API) stampRequestID(ctx huma.Context, _ string, v any) (any, error) {
	if p, ok := v.(*Problem); ok {
		if p.RequestID == "" {
			p.RequestID = requestID(ctx.Context())
		}
		a.logProblem(ctx, p)
	}
	return v, nil
}

// logProblem writes every error answer to the server log, with the fields that failed validation, so a failure the
// browser shows can be found in the log by its request ID. Values sent by the client are never in a Problem.
// Unauthenticated and not-found answers are routine (expired sessions, probes) and only logged at debug level.
func (a *API) logProblem(ctx huma.Context, p *Problem) {
	if p.Status < 400 {
		return
	}
	level := slog.LevelWarn
	switch {
	case p.Status >= 500:
		level = slog.LevelError
	case p.Status == http.StatusUnauthorized || p.Status == http.StatusNotFound:
		level = slog.LevelDebug
	}
	attrs := []any{"status", p.Status, "code", p.Code, "method", ctx.Method(), "path", ctx.URL().Path, "request_id", p.RequestID}
	if op := ctx.Operation(); op != nil {
		attrs = append(attrs, "operation", op.OperationID)
	}
	if p.Detail != "" {
		attrs = append(attrs, "detail", p.Detail)
	}
	for i, e := range p.Errors {
		if i == 5 {
			attrs = append(attrs, "more_errors", len(p.Errors)-5)
			break
		}
		attrs = append(attrs, fmt.Sprintf("error%d", i+1), strings.TrimSpace(e.Location+" "+e.Message))
	}
	a.log.Log(ctx.Context(), level, "request answered with an error", attrs...)
}

// ---- middleware ---------------------------------------------------------

func isUnsafe(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

func bearerOf(h string) string {
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// requestOrigin derives the origin this request was addressed to.
func requestOrigin(ctx huma.Context) string {
	scheme := "http"
	if ctx.TLS() != nil || strings.EqualFold(ctx.Header("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + ctx.Host()
}

func (a *API) originAllowed(ctx huma.Context) bool {
	origin := ctx.Header("Origin")
	if origin == "" {
		return false
	}
	if u, err := url.Parse(origin); err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	if strings.EqualFold(origin, requestOrigin(ctx)) {
		return true
	}
	for _, o := range a.Config.AllowedOrigins {
		if strings.EqualFold(strings.TrimRight(o, "/"), origin) {
			return true
		}
	}
	return false
}

func (a *API) writeProblem(ctx huma.Context, p *Problem) {
	if p.RequestID == "" {
		p.RequestID = requestID(ctx.Context())
	}
	a.logProblem(ctx, p)
	for k, vs := range p.headers {
		for _, v := range vs {
			ctx.SetHeader(k, v)
		}
	}
	ctx.SetHeader("Content-Type", "application/problem+json")
	ctx.SetStatus(p.Status)
	_ = json.NewEncoder(ctx.BodyWriter()).Encode(p)
}

func isPublic(op *huma.Operation) bool {
	if op == nil {
		return true
	}
	v, _ := op.Metadata["public"].(bool)
	return v
}

func (a *API) middleware(_ huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		id := uuid.NewString()
		ctx.SetHeader("X-Request-Id", id)
		ctx.SetHeader("Cache-Control", "no-store")
		ctx.SetHeader("X-Content-Type-Options", "nosniff")
		// The application origin also hosts the reader (ADR-0131), so no API response, including book bytes, covers
		// and comic pages, may ever run as an active document here.
		ctx.SetHeader("Content-Security-Policy", "sandbox; default-src 'none'")
		ctx = huma.WithValue(ctx, keyRequestID, id)
		op := ctx.Operation()

		// An MCP tool running an operation in process as its connection's person (ADR-0149).
		if ap := agentPrincipal(ctx.Context()); ap != nil {
			if !agentAllowed(op) {
				a.writeProblem(ctx, a.toProblem(ctx.Context(), apperr.New(http.StatusForbidden, "agent_not_allowed", "Agents cannot use this operation.")))
				return
			}
			if admin, _ := op.Metadata["admin"].(bool); admin && !ap.IsAdmin {
				a.writeProblem(ctx, a.toProblem(ctx.Context(), apperr.ErrAdminRequired))
				return
			}
			next(huma.WithValue(ctx, keyPrincipal, ap))
			return
		}

		if isPublic(op) {
			// Browser login and first-run setup are cross-site request targets: require an allowed Origin.
			if op != nil && (op.OperationID == "webLogin" || op.OperationID == "setupAdmin") && !a.originAllowed(ctx) {
				a.writeProblem(ctx, a.toProblem(ctx.Context(), apperr.ErrCSRF))
				return
			}
			next(ctx)
			return
		}

		cred := accounts.Credential{Bearer: bearerOf(ctx.Header("Authorization"))}
		if c, err := huma.ReadCookie(ctx, CookieName); err == nil && c != nil {
			cred.Cookie = c.Value
		}
		p, err := a.Accounts.Authenticate(ctx.Context(), cred)
		if err != nil {
			a.writeProblem(ctx, a.toProblem(ctx.Context(), err))
			return
		}
		if p.Kind == "web" && isUnsafe(ctx.Method()) {
			if !a.originAllowed(ctx) || !accounts.ValidCSRF(p.CookieToken, ctx.Header("X-CSRF-Token")) {
				a.writeProblem(ctx, a.toProblem(ctx.Context(), apperr.ErrCSRF))
				return
			}
		}
		if op != nil {
			if admin, _ := op.Metadata["admin"].(bool); admin && !p.IsAdmin {
				a.writeProblem(ctx, a.toProblem(ctx.Context(), apperr.ErrAdminRequired))
				return
			}
		}
		next(huma.WithValue(ctx, keyPrincipal, p))
	}
}

func principal(ctx context.Context) *accounts.Principal {
	p, _ := ctx.Value(keyPrincipal).(*accounts.Principal)
	return p
}

func (a *API) actor(ctx context.Context) progress.Actor {
	p := principal(ctx)
	return progress.Actor{UserID: p.UserID, SessionID: p.SessionID, DeviceName: p.DeviceName}
}

// ---- shared helpers -----------------------------------------------------

var stdErrors = []int{400, 401, 403, 404, 409, 412, 422, 429, 503}

var secured = []map[string][]string{{"bearer": {}}, {"browserSession": {}, "csrf": {}}}

func op(id, method, path, summary string, tags ...string) huma.Operation {
	return huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Tags: tags, Errors: stdErrors,
		DefaultStatus: 0}
}

func publicOp(o huma.Operation) huma.Operation {
	o.Metadata = map[string]any{"public": true}
	o.Security = []map[string][]string{}
	return o
}

func adminOp(o huma.Operation) huma.Operation {
	o.Metadata = map[string]any{"admin": true}
	return o
}

type pageQuery struct {
	Page int `query:"page" default:"0" minimum:"0" maximum:"9007199254740991"`
	Size int `query:"size" default:"50" minimum:"1" doc:"Cap at 200"`
}

func (p pageQuery) normalized() (page, size int) {
	size = p.Size
	if size > 200 {
		size = 200
	}
	return p.Page, size
}

func now() time.Time { return time.Now().UTC() }
