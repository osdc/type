package api

import (
	"crypto/subtle"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/codelif/type/internal/auth"
	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/settings"
)

// mountAdmin registers the super-admin panel routes. Only called when an admin
// password is configured. Login is credential-based (env ADMIN_USER/PASSWORD)
// and issues a dedicated admin session cookie, independent of player auth.
func (d Deps) mountAdmin(r chi.Router) {
	r.Route("/admin", func(r chi.Router) {
		r.Post("/login", d.handleAdminLogin)
		r.Post("/logout", d.handleAdminLogout)
		r.Get("/me", d.handleAdminMe)

		r.Group(func(r chi.Router) {
			r.Use(d.requireAdmin)
			r.Get("/settings", d.handleAdminGetSettings)
			r.Put("/settings", d.handleAdminUpdateSettings)
			r.Get("/users", d.handleAdminListUsers)
			r.Patch("/users/{id}", d.handleAdminUpdateUser)
			r.Post("/users/{id}/reset-sessions", d.handleAdminResetSessions)
		})
	})
}

// requireAdmin rejects requests without a valid admin session.
func (d Deps) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !d.adminAuthed(r) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "admin login required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// adminAuthed reports whether the request carries a valid admin session.
func (d Deps) adminAuthed(r *http.Request) bool {
	c, err := r.Cookie(auth.AdminCookie)
	if err != nil {
		return false
	}
	return d.Sessions.ResolveAdmin(r.Context(), c.Value)
}

// handleAdminLogin validates env credentials and issues an admin session.
func (d Deps) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	// Constant-time comparison to avoid leaking credential length/content.
	userOK := subtle.ConstantTimeCompare([]byte(body.Username), []byte(d.Cfg.AdminUser)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(body.Password), []byte(d.Cfg.AdminPassword)) == 1
	if !userOK || !passOK {
		writeError(w, http.StatusUnauthorized, "BAD_CREDENTIALS", "invalid username or password")
		return
	}
	token, err := d.Sessions.CreateAdmin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not create session")
		return
	}
	d.Sessions.SetAdminCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleAdminLogout destroys the admin session.
func (d Deps) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.AdminCookie); err == nil {
		_ = d.Sessions.DestroyAdmin(r.Context(), c.Value)
	}
	d.Sessions.ClearAdminCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// handleAdminMe reports whether the caller has an active admin session.
func (d Deps) handleAdminMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": d.adminAuthed(r)})
}

// handleAdminGetSettings returns the editable global settings.
func (d Deps) handleAdminGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"settings": d.Settings.All(r.Context())})
}

// handleAdminUpdateSettings applies a partial update of the global settings.
func (d Deps) handleAdminUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OrganizersEnabled *bool `json:"organizers_enabled"`
		PublicFeedEnabled *bool `json:"public_feed_enabled"`
		LoginEnabled      *bool `json:"login_enabled"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	ctx := r.Context()
	updates := []struct {
		key string
		val *bool
	}{
		{settings.KeyOrganizersEnabled, body.OrganizersEnabled},
		{settings.KeyPublicFeedEnabled, body.PublicFeedEnabled},
		{settings.KeyLoginEnabled, body.LoginEnabled},
	}
	for _, u := range updates {
		if u.val == nil {
			continue
		}
		if err := d.Settings.SetBool(ctx, u.key, *u.val); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not save settings")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": d.Settings.All(ctx)})
}

// adminUser is the admin-facing view of a player.
type adminUser struct {
	ID          string `json:"id"`
	Login       string `json:"login"`
	DisplayName string `json:"displayName"`
	AvatarURL   string `json:"avatarUrl"`
	IsOrganizer bool   `json:"isOrganizer"`
	Banned      bool   `json:"banned"`
	CreatedAt   string `json:"createdAt"`
}

func toAdminUser(p sqlc.Player) adminUser {
	return adminUser{
		ID:          p.ID,
		Login:       p.Login,
		DisplayName: p.DisplayName,
		AvatarURL:   p.AvatarUrl,
		IsOrganizer: p.IsOrganizer,
		Banned:      p.Banned,
		CreatedAt:   p.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

// handleAdminListUsers lists all players for moderation.
func (d Deps) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	players, err := d.Queries.ListPlayers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not list users")
		return
	}
	out := make([]adminUser, 0, len(players))
	for _, p := range players {
		out = append(out, toAdminUser(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

// handleAdminUpdateUser applies a partial update: rename, organizer role, or ban.
// Banning a user also revokes their active sessions so the lockout is immediate.
func (d Deps) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		DisplayName *string `json:"displayName"`
		IsOrganizer *bool   `json:"isOrganizer"`
		Banned      *bool   `json:"banned"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	ctx := r.Context()

	if body.DisplayName != nil {
		name := *body.DisplayName
		if len(name) == 0 || len(name) > 120 {
			writeError(w, http.StatusBadRequest, "VALIDATION", "displayName must be 1-120 characters")
			return
		}
		if _, err := d.Queries.SetPlayerDisplayName(ctx, sqlc.SetPlayerDisplayNameParams{ID: id, DisplayName: name}); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not rename user")
			return
		}
	}
	if body.IsOrganizer != nil {
		if _, err := d.Queries.SetPlayerOrganizer(ctx, sqlc.SetPlayerOrganizerParams{ID: id, IsOrganizer: *body.IsOrganizer}); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update role")
			return
		}
	}
	if body.Banned != nil {
		if _, err := d.Queries.SetPlayerBanned(ctx, sqlc.SetPlayerBannedParams{ID: id, Banned: *body.Banned}); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update ban status")
			return
		}
		if *body.Banned {
			_ = d.Sessions.DestroyAllForPlayer(ctx, id)
		}
	}

	p, err := d.Queries.GetPlayer(ctx, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
		return
	}
	writeJSON(w, http.StatusOK, toAdminUser(p))
}

// handleAdminResetSessions force-logs-out a user across all devices.
func (d Deps) handleAdminResetSessions(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := d.Sessions.DestroyAllForPlayer(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not reset sessions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
