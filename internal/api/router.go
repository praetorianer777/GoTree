// Package api wires the HTTP routes: the JSON API under /api and the
// embedded single-page app for everything else.
package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/praetorianer777/gotree/internal/media"
	"github.com/praetorianer777/gotree/internal/store"
)

// Server holds the dependencies of the HTTP handlers.
type Server struct {
	Store *store.Store
	// Files holds uploaded media; MaxUpload is the size limit in bytes.
	Files     media.Files
	MaxUpload int64
	Version   string
	// Frontend is the built SPA (web/dist); see web.Dist.
	Frontend fs.FS
	Log      *slog.Logger
	// Immich makes the Immich client; nil means the real one.
	Immich ImmichFactory
	// TrustedProxies are the reverse proxies whose X-Forwarded-For header
	// names the client; see clientIP.
	TrustedProxies []netip.Prefix
	// SetupCode must be entered on the setup screen when it is opened from
	// another machine (see NewSetupCode). Left empty, a random code nobody
	// knows is used, so setup works only from the server's own machine.
	SetupCode string

	throttle      *loginThrottle
	tokenThrottle *loginThrottle
	immichOnce    sync.Once
	immichCache   *immichState
	heavy         chan struct{}
}

// Handler builds the complete HTTP handler.
func (s *Server) Handler() http.Handler {
	if s.throttle == nil {
		s.throttle = newLoginThrottle()
	}
	if s.SetupCode == "" {
		s.SetupCode = NewSetupCode()
	}
	// Separate from the login throttle, so a script with a stale token
	// does not lock its owner out of the browser.
	if s.tokenThrottle == nil {
		s.tokenThrottle = newLoginThrottle()
	}
	if s.heavy == nil {
		s.heavy = make(chan struct{}, 1)
	}

	r := chi.NewRouter()
	r.Use(bodyDeadline)
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)

	r.Route("/api", func(r chi.Router) {
		r.Use(noCache)
		// Refuses state-changing requests from other origins (CSRF), based on
		// Sec-Fetch-Site and Origin; same-origin requests and non-browser
		// clients pass.
		r.Use(skipCSRFForBearer(http.NewCrossOriginProtection().Handler))

		r.Get("/health", s.health)
		r.Get("/auth/state", s.authState)
		r.Post("/auth/setup", s.setup)
		r.Post("/auth/login", s.login)
		r.Post("/auth/logout", s.logout)
		r.Get("/auth/links/{token}", s.accountLink)
		r.Post("/auth/links/{token}", s.useAccountLink)
		r.Get("/openapi.json", s.openAPI)
		s.shareRoutes(r)

		// Accounts and members are managed in the browser only, and work for
		// users who belong to no tree yet.
		r.Group(func(r chi.Router) {
			r.Use(s.authenticate)
			r.Use(requireBrowserSession)
			s.accountRoutes(r)
			s.memberRoutes(r)
			r.Group(func(r chi.Router) {
				r.Use(requireAdmin)
				s.userRoutes(r)
			})
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireSession)
			r.Use(requireBrowserSession)
			s.apiTokenRoutes(r)
			// The backup covers the whole instance, password hashes included,
			// which is more than a token bound to one tree may reach.
			r.Get("/backup", s.backup)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireSession)
			r.Use(requireEditor)
			s.resourceRoutes(r)
			s.sourceRoutes(r)
			s.mediaRoutes(r)
			s.qualityRoutes(r)
			importer := s.allow(need(store.ScopeImportWrite).creates())
			r.With(importer).Post("/import/gedcom", s.importGEDCOM)
			r.With(importer).Post("/import/gramps", s.importGramps)
			// Without the private flag the export reduces living people to
			// their names.
			r.With(s.need(store.ScopeExportRead)).Get("/export/gedcom", s.exportGEDCOM)
			r.With(s.allow(need(store.ScopeExportRead).withPrivate())).Get("/export/verify", s.verifyExport)
			s.shareLinkRoutes(r)
			s.calendarFeedRoutes(r)
			s.researchRoutes(r)
			s.transcriptionRoutes(r)
			s.heirloomRoutes(r)
			s.storyRoutes(r)
			s.statsRoutes(r)
			s.immichRoutes(r)
		})

		r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not found")
		})
		r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		})
	})

	r.Get("/ical/{file}", s.icalFeed)
	r.Handle("/*", spaHandler(s.Frontend))
	return r
}

type healthResponse struct {
	Status   string `json:"status"`
	Version  string `json:"version"`
	Database string `json:"database"`
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	resp := healthResponse{Status: "ok", Version: s.Version, Database: "ok"}
	status := http.StatusOK
	if err := s.Store.DB.PingContext(ctx); err != nil {
		s.Log.Error("health: database ping failed", "err", err)
		resp.Status, resp.Database = "degraded", "unreachable"
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, resp)
}

// noCache marks API responses as not cacheable. Unlike chi's NoCache it
// keeps If-None-Match and If-Modified-Since, so media handlers that opt into
// caching with privateMediaCache can still answer a revalidation with 304.
func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-cache, no-store, no-transform, must-revalidate, private, max-age=0")
		h.Set("Expires", "Thu, 01 Jan 1970 00:00:00 GMT")
		h.Set("Pragma", "no-cache")
		h.Set("X-Accel-Expires", "0")
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			// No includeSubDomains: other services on sibling hosts of a
			// self-hosted instance may still need plain HTTP.
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}
