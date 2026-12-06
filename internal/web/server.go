// Package web wires HTTP routes, middleware and Datastar SSE handlers.
package web

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ubersl0th/musikk-kalender/assets"
	"github.com/ubersl0th/musikk-kalender/internal/auth"
	"github.com/ubersl0th/musikk-kalender/internal/store"
	"github.com/ubersl0th/musikk-kalender/ui"
)

type Server struct {
	store  *store.Store
	auth   *auth.Auth
	assets *assets.Assets
	now    func() time.Time
	log    *slog.Logger
}

func New(st *store.Store, a *auth.Auth, as *assets.Assets, now func() time.Time, log *slog.Logger) *Server {
	return &Server{store: st, auth: a, assets: as, now: now, log: log}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /assets/", s.assets.Handler())
	mux.HandleFunc("GET /healthz", s.healthz)

	// Public
	mux.HandleFunc("GET /{$}", s.calendarPage)
	mux.HandleFunc("GET /days/{day}", s.openDoor)
	mux.HandleFunc("GET /days/{day}/reveal", s.revealDoor)

	// Admin
	mux.HandleFunc("GET /admin/login", s.loginPage)
	mux.HandleFunc("POST /admin/login", s.login)
	mux.Handle("POST /admin/logout", s.requireAdmin(http.HandlerFunc(s.logout)))
	mux.Handle("GET /admin", s.requireAdmin(http.HandlerFunc(s.adminOverview)))
	mux.Handle("GET /admin/{$}", s.requireAdmin(http.HandlerFunc(s.adminOverview)))
	mux.Handle("GET /admin/days/{day}", s.requireAdmin(http.HandlerFunc(s.adminEdit)))
	mux.Handle("POST /admin/days/{day}", s.requireAdmin(http.HandlerFunc(s.adminSave)))
	mux.Handle("POST /admin/days/{day}/clear", s.requireAdmin(http.HandlerFunc(s.adminClear)))
	mux.Handle("POST /admin/preview", s.requireAdmin(http.HandlerFunc(s.adminPreview)))

	return s.recoverer(securityHeaders(sameOriginPosts(mux)))
}

func (s *Server) head(title, desc string) ui.Head {
	return ui.Head{
		Title:       title,
		Description: desc,
		CSS:         s.assets.URL("css/output.css"),
		Datastar:    s.assets.URL("js/datastar.js"),
		Storage:     s.assets.URL("js/storage.js"),
	}
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		http.Error(w, "db down", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok"))
}

// dayParam parses {day} and checks it is 1..24.
func dayParam(r *http.Request) (int, bool) {
	d, err := strconv.Atoi(r.PathValue("day"))
	return d, err == nil && d >= 1 && d <= 24
}

const csp = "default-src 'self'; " +
	// Datastar evaluates expressions with Function(), which needs unsafe-eval.
	"script-src 'self' 'unsafe-eval'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: https://i.ytimg.com; " +
	"font-src 'self'; " +
	"frame-src https://www.youtube-nocookie.com; " +
	"connect-src 'self'; " +
	"base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		// HSTS only on HTTPS (directly, or via a TLS-terminating proxy like
		// Fly.io), so plain-http local dev on localhost is unaffected.
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// sameOriginPosts rejects state-changing requests that are not same-origin
// Datastar requests. Together with SameSite=Strict cookies this covers CSRF.
func sameOriginPosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("Datastar-Request") != "true" || !sameOrigin(r) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin":
		return true
	case "cross-site", "same-site":
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.log.Error("panic", "err", v, "path", r.URL.Path)
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func noCache(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-cache")
}
