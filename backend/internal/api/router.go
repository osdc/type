// Package api wires HTTP routes onto a chi router. Feature packages register
// their handlers here as they are built out.
package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"

	"github.com/osdc/type/internal/analytics"
	"github.com/osdc/type/internal/auth"
	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/config"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/enrollment"
	"github.com/osdc/type/internal/leaderboard"
	"github.com/osdc/type/internal/review"
	"github.com/osdc/type/internal/run"
	"github.com/osdc/type/internal/settings"
)

// Deps carries the shared dependencies handlers need.
type Deps struct {
	Cfg          *config.Config
	Auth         *auth.Service
	Sessions     *auth.Sessions
	GitHub       *auth.GitHubAuth
	Competitions *competition.Service
	Enroll       *enrollment.Service
	Run          *run.Engine
	Leaderboard  *leaderboard.Service
	Review       *review.Service
	Settings     *settings.Service
	Analytics    *analytics.Service
	Queries      *sqlc.Queries
}

// NewRouter builds the top-level HTTP router.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(d.securityHeaders)
	// NOTE: middleware.Timeout is intentionally NOT applied globally. It cancels the
	// request context, which would kill long-lived WebSocket runs (the /ws gateway)
	// the moment a run outlives the timeout. It is applied only to the REST /api group.

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{d.Cfg.FrontendURL},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))
	r.Use(d.requireTrustedOrigin)

	// Resolve sessions for every request (non-rejecting).
	r.Use(d.Auth.Middleware)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Serve only public avatar files from local disk. URLs are versioned by the
	// uploader, so a long cache lifetime is safe.
	avatars := http.StripPrefix("/uploads/avatars/", http.FileServer(noDirFS{fs: http.Dir(filepath.Join(d.Cfg.UploadDir, "avatars"))}))
	r.Handle("/uploads/avatars/*", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		avatars.ServeHTTP(w, r)
	}))

	// OAuth endpoints.
	r.Route("/auth/github", func(r chi.Router) {
		r.Get("/login", d.GitHub.Login)
		r.Get("/callback", d.GitHub.Callback)
		r.Post("/logout", d.GitHub.Logout)
	})

	// Development-only login bypass (no GitHub round-trip).
	if d.Cfg.DevAuth {
		r.Post("/auth/dev-login", d.Auth.DevLogin)
	}

	r.Route("/api", func(r chi.Router) {
		// REST endpoints are short-lived; cap them. (The WebSocket /ws route below is
		// deliberately outside this group so it is not force-cancelled mid-run.)
		r.Use(middleware.Timeout(30 * time.Second))

		// Super-admin panel (env-credentialed). Only mounted when a password is set.
		if d.Cfg.AdminConfigured() {
			d.mountAdmin(r)
		}

		r.Get("/me", d.handleMe)
		r.Get("/languages", d.handleListLanguages)
		r.Get("/feed", d.handlePublicFeed)
		r.With(httprate.LimitByIP(120, time.Minute)).Get("/practice", d.handlePractice)
		r.With(httprate.LimitByIP(120, time.Minute)).Get("/practice/runs/{id}", d.handlePracticeRun)
		r.Get("/users/{username}", d.handleGetProfile)

		// Authenticated routes.
		r.Group(func(r chi.Router) {
			r.Use(d.Auth.RequireAuth)

			// Competition hosting/management. Open to any authenticated user unless
			// the super-admin has locked hosting to the organizer allowlist.
			r.Route("/competitions", func(r chi.Router) {
				r.Use(d.requireHost)
				// Per-IP budget shared across all competition/review mutations, to
				// throttle competition-spam and review-decision flooding.
				writeLimit := httprate.LimitByIP(30, time.Minute)
				r.With(writeLimit).Post("/", d.handleCreateCompetition)
				r.Get("/", d.handleListCompetitions)
				r.Get("/{id}", d.handleGetCompetition)
				r.With(writeLimit).Patch("/{id}", d.handleUpdateCompetition)
				r.With(writeLimit).Delete("/{id}", d.handleDeleteCompetition)
				r.With(writeLimit).Post("/{id}/transition", d.handleTransitionCompetition)
				r.With(writeLimit).Post("/{id}/visibility", d.handleSetVisibility)

				// Anti-cheat review (organizer).
				r.Get("/{id}/flagged", d.handleListFlagged)
				r.Get("/{id}/attempts/{attemptId}/replay", d.handleReplayAttempt)
				r.Get("/{id}/players/{playerId}/fingerprint", d.handleFingerprint)
				r.With(writeLimit).Post("/{id}/attempts/{attemptId}/review", d.handleReviewAttempt)
			})

			// Self-service profile editing. Rate-limited per IP: avatar uploads
			// trigger image decode+resize, so they are kept tighter than text edits.
			r.With(httprate.LimitByIP(20, time.Minute)).Patch("/me/profile", d.handleUpdateProfile)
			r.With(httprate.LimitByIP(10, time.Minute)).Post("/me/avatar", d.handleUploadAvatar)
			r.With(httprate.LimitByIP(10, time.Minute)).Delete("/me/avatar", d.handleResetAvatar)

			// Player: my competitions + join-code view + enroll.
			r.Get("/me/competitions", d.handleMyCompetitions)
			// Per-IP limit on join-code lookup/enroll throttles code enumeration. The
			// limiter is shared across both routes so the budget is per-IP, not per-route.
			codeLimit := httprate.LimitByIP(60, time.Minute)
			leaderboardLimit := httprate.LimitByIP(240, time.Minute)
			r.With(codeLimit).Get("/c/{code}", d.handleGetCompetitionByCode)
			r.With(codeLimit).Post("/c/{code}/enroll", d.handleEnroll)
			r.With(leaderboardLimit).Get("/c/{code}/leaderboard", d.handleLeaderboard)
			r.Get("/c/{code}/attempts/{attemptId}/analytics", d.handleAttemptAnalytics)
		})
	})

	// WebSocket run gateway (auth required via cookie session).
	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.With(httprate.LimitByIP(60, time.Minute)).Get("/ws", d.handleWS)
	})

	return r
}

// securityHeaders sets conservative response headers on every route. The backend
// serves JSON and a small set of static avatar files (never HTML documents), so
// framing and content sniffing should always be denied. HSTS is emitted only in
// production (https), where a TLS-terminating proxy sits in front.
func (d Deps) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if d.Cfg.IsProduction() {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (d Deps) requireTrustedOrigin(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, raw := range []string{d.Cfg.FrontendURL, d.Cfg.PublicBaseURL} {
		if origin := originOf(raw); origin != "" {
			allowed[origin] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			if allowed[origin] {
				next.ServeHTTP(w, r)
				return
			}
			writeError(w, http.StatusForbidden, "BAD_ORIGIN", "request origin is not trusted")
			return
		}
		if ref := r.Header.Get("Referer"); ref != "" {
			if allowed[originOf(ref)] {
				next.ServeHTTP(w, r)
				return
			}
			writeError(w, http.StatusForbidden, "BAD_ORIGIN", "request referrer is not trusted")
			return
		}
		if hasCookie(r, auth.SessionCookie) || hasCookie(r, auth.AdminCookie) {
			writeError(w, http.StatusForbidden, "BAD_ORIGIN", "missing origin on cookie-authenticated request")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func hasCookie(r *http.Request, name string) bool {
	_, err := r.Cookie(name)
	return err == nil
}

type noDirFS struct {
	fs http.FileSystem
}

func (n noDirFS) Open(name string) (http.File, error) {
	f, err := n.fs.Open(name)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if st.IsDir() {
		_ = f.Close()
		return nil, os.ErrNotExist
	}
	return f, nil
}

// handleMe returns the authenticated player, or 200 with authenticated=false.
// It also surfaces global flags the frontend uses to gate UI (organizer console,
// public feed).
func (d Deps) handleMe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	hostingLocked := d.Settings.HostingLocked(ctx)
	publicFeedEnabled := d.Settings.PublicFeedEnabled(ctx)

	p, ok := auth.PlayerFrom(ctx)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated":     false,
			"hostingLocked":     hostingLocked,
			"publicFeedEnabled": publicFeedEnabled,
		})
		return
	}
	// canHost mirrors the requireHost gate: open to everyone unless hosting is
	// locked, in which case only admin-granted organizers may host.
	canHost := !hostingLocked || p.IsOrganizer
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"player": map[string]any{
			"id":          p.ID,
			"login":       p.Login,
			"username":    p.Username,
			"displayName": p.DisplayName,
			"avatarUrl":   p.AvatarUrl,
			"isOrganizer": p.IsOrganizer,
		},
		"hostingLocked":     hostingLocked,
		"canHost":           canHost,
		"publicFeedEnabled": publicFeedEnabled,
	})
}

// writeJSON is a small shared helper for JSON responses.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
