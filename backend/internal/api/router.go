// Package api wires HTTP routes onto a chi router. Feature packages register
// their handlers here as they are built out.
package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"

	"github.com/codelif/type/internal/auth"
	"github.com/codelif/type/internal/competition"
	"github.com/codelif/type/internal/config"
	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/enrollment"
	"github.com/codelif/type/internal/leaderboard"
	"github.com/codelif/type/internal/review"
	"github.com/codelif/type/internal/run"
	"github.com/codelif/type/internal/settings"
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
	Queries      *sqlc.Queries
}

// NewRouter builds the top-level HTTP router.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	// NOTE: middleware.Timeout is intentionally NOT applied globally. It cancels the
	// request context, which would kill long-lived WebSocket runs (the /ws gateway)
	// the moment a run outlives the timeout. It is applied only to the REST /api group.

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{d.Cfg.FrontendURL},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	// Resolve sessions for every request (non-rejecting).
	r.Use(d.Auth.Middleware)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Serve uploaded files (avatars) from local disk. URLs are versioned by the
	// uploader, so a long cache lifetime is safe.
	uploads := http.StripPrefix("/uploads/", http.FileServer(http.Dir(d.Cfg.UploadDir)))
	r.Handle("/uploads/*", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		uploads.ServeHTTP(w, r)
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
		r.Get("/users/{username}", d.handleGetProfile)

		// Authenticated routes.
		r.Group(func(r chi.Router) {
			r.Use(d.Auth.RequireAuth)

			// Competition hosting/management. Open to any authenticated user unless
			// the super-admin has locked hosting to the organizer allowlist.
			r.Route("/competitions", func(r chi.Router) {
				r.Use(d.requireHost)
				r.Post("/", d.handleCreateCompetition)
				r.Get("/", d.handleListCompetitions)
				r.Get("/{id}", d.handleGetCompetition)
				r.Patch("/{id}", d.handleUpdateCompetition)
				r.Delete("/{id}", d.handleDeleteCompetition)
				r.Post("/{id}/transition", d.handleTransitionCompetition)
				r.Post("/{id}/visibility", d.handleSetVisibility)

				// Anti-cheat review (organizer).
				r.Get("/{id}/flagged", d.handleListFlagged)
				r.Get("/{id}/attempts/{attemptId}/replay", d.handleReplayAttempt)
				r.Get("/{id}/players/{playerId}/fingerprint", d.handleFingerprint)
				r.Post("/{id}/attempts/{attemptId}/review", d.handleReviewAttempt)
			})

			// Self-service profile editing.
			r.Patch("/me/profile", d.handleUpdateProfile)
			r.Post("/me/avatar", d.handleUploadAvatar)
			r.Delete("/me/avatar", d.handleResetAvatar)

			// Player: my competitions + join-code view + enroll.
			r.Get("/me/competitions", d.handleMyCompetitions)
			// Per-IP limit on join-code lookup/enroll throttles code enumeration. The
			// limiter is shared across both routes so the budget is per-IP, not per-route.
			// The leaderboard is intentionally excluded (clients poll it live).
			codeLimit := httprate.LimitByIP(60, time.Minute)
			r.With(codeLimit).Get("/c/{code}", d.handleGetCompetitionByCode)
			r.With(codeLimit).Post("/c/{code}/enroll", d.handleEnroll)
			r.Get("/c/{code}/leaderboard", d.handleLeaderboard)
		})
	})

	// WebSocket run gateway (auth required via cookie session).
	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Get("/ws", d.handleWS)
	})

	return r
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
