package api

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/osdc/type/internal/auth"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/id"
	"github.com/osdc/type/internal/settings"
)

// mountAdmin registers the super-admin panel routes. Only called when an admin
// password is configured. Login is credential-based (env ADMIN_USER/PASSWORD)
// and issues a dedicated admin session cookie, independent of player auth.
func (d Deps) mountAdmin(r chi.Router) {
	r.Route("/admin", func(r chi.Router) {
		// Throttle credential guessing on the unauthenticated login endpoint.
		r.With(httprate.LimitByIP(5, time.Minute)).Post("/login", d.handleAdminLogin)
		r.Post("/logout", d.handleAdminLogout)
		r.Get("/me", d.handleAdminMe)

		r.Group(func(r chi.Router) {
			r.Use(d.requireAdmin)
			r.Get("/stats", d.handleAdminStats)
			r.Get("/settings", d.handleAdminGetSettings)
			r.Put("/settings", d.handleAdminUpdateSettings)
			r.Get("/users", d.handleAdminListUsers)
			r.Get("/users/{id}", d.handleAdminGetUser)
			r.Patch("/users/{id}", d.handleAdminUpdateUser)
			r.Post("/users/{id}/reset-sessions", d.handleAdminResetSessions)
			r.Get("/competitions", d.handleAdminListCompetitions)
			r.Get("/competitions/{id}", d.handleAdminGetCompetition)
			r.Post("/competitions/{id}/transition", d.handleAdminTransitionCompetition)
			r.Post("/competitions/{id}/visibility", d.handleAdminSetVisibility)
			r.Delete("/competitions/{id}", d.handleAdminDeleteCompetition)
			r.Get("/audit", d.handleAdminListAudit)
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

	// Issue a Player session so the admin can use the organizer and player apps
	player, err := d.Queries.UpsertPlayer(r.Context(), sqlc.UpsertPlayerParams{
		ID:          id.New(id.Player),
		GithubID:    2, // reserved synthetic identity for admin
		Login:       "admin",
		DisplayName: "Administrator",
		AvatarUrl:   "",
	})
	if err == nil {
		// Ensure the admin player has organizer rights
		_, _ = d.Queries.SetPlayerOrganizer(r.Context(), sqlc.SetPlayerOrganizerParams{
			ID:          player.ID,
			IsOrganizer: true,
		})
		if playerToken, err := d.Sessions.Create(r.Context(), player.ID); err == nil {
			d.Sessions.SetCookie(w, playerToken)
		}
	}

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
		HostingLocked     *bool `json:"hosting_locked"`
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
		{settings.KeyHostingLocked, body.HostingLocked},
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
		d.audit(ctx, "settings.update", "setting", u.key, strconv.FormatBool(*u.val))
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": d.Settings.All(ctx)})
}

// adminUser is the admin-facing view of a player.
type adminUser struct {
	ID           string `json:"id"`
	Login        string `json:"login"`
	Username     string `json:"username"`
	DisplayName  string `json:"displayName"`
	AvatarURL    string `json:"avatarUrl"`
	IsOrganizer  bool   `json:"isOrganizer"`
	Banned       bool   `json:"banned"`
	BannedReason string `json:"bannedReason"`
	CreatedAt    string `json:"createdAt"`
}

func toAdminUser(p sqlc.Player) adminUser {
	return adminUser{
		ID:           p.ID,
		Login:        p.Login,
		Username:     p.Username,
		DisplayName:  p.DisplayName,
		AvatarURL:    p.AvatarUrl,
		IsOrganizer:  p.IsOrganizer,
		Banned:       p.Banned,
		BannedReason: p.BannedReason,
		CreatedAt:    p.CreatedAt.Format(time.RFC3339),
	}
}

// handleAdminListUsers lists players for moderation with optional search/filter
// and pagination (?q=, ?filter=organizers|banned, ?limit=, ?offset=).
func (d Deps) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var qp *string
	if q != "" {
		qp = &q
	}
	filter := r.URL.Query().Get("filter")
	players, err := d.Queries.SearchPlayers(r.Context(), sqlc.SearchPlayersParams{
		Q:              qp,
		OrganizersOnly: filter == "organizers",
		BannedOnly:     filter == "banned",
		Lim:            int32(queryInt(r, "limit", 100, 500)),
		Off:            int32(queryInt(r, "offset", 0, 1<<30)),
	})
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

// handleAdminGetUser returns a single user with activity stats.
func (d Deps) handleAdminGetUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := d.Queries.GetPlayer(ctx, chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
		return
	}
	hosted, _ := d.Queries.CountCompetitionsHostedByGitHubID(ctx, p.GithubID)
	played, _ := d.Queries.CountEnrollmentsByPlayer(ctx, p.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":             toAdminUser(p),
		"competitionsHost": hosted,
		"competitionsPlay": played,
	})
}

// handleAdminUpdateUser applies a partial update: rename, username, organizer
// role, or ban (with reason). Banning revokes active sessions immediately.
func (d Deps) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		DisplayName  *string `json:"displayName"`
		Username     *string `json:"username"`
		IsOrganizer  *bool   `json:"isOrganizer"`
		Banned       *bool   `json:"banned"`
		BannedReason *string `json:"bannedReason"`
		ResetAvatar  *bool   `json:"resetAvatar"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	ctx := r.Context()

	if body.DisplayName != nil {
		name := strings.TrimSpace(*body.DisplayName)
		if len(name) == 0 || len(name) > 120 {
			writeError(w, http.StatusBadRequest, "VALIDATION", "displayName must be 1-120 characters")
			return
		}
		if _, err := d.Queries.SetPlayerDisplayName(ctx, sqlc.SetPlayerDisplayNameParams{ID: id, DisplayName: name}); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not rename user")
			return
		}
		d.audit(ctx, "user.rename", "player", id, name)
	}
	if body.Username != nil {
		uname, ok := normalizeUsername(*body.Username)
		if !ok {
			writeError(w, http.StatusBadRequest, "VALIDATION", usernameRule)
			return
		}
		if _, err := d.Queries.SetPlayerUsername(ctx, sqlc.SetPlayerUsernameParams{ID: id, Username: uname}); err != nil {
			if isUniqueViolation(err) {
				writeError(w, http.StatusConflict, "USERNAME_TAKEN", "username is taken")
				return
			}
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update username")
			return
		}
		d.audit(ctx, "user.username", "player", id, uname)
	}
	if body.IsOrganizer != nil {
		if _, err := d.Queries.SetPlayerOrganizer(ctx, sqlc.SetPlayerOrganizerParams{ID: id, IsOrganizer: *body.IsOrganizer}); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update role")
			return
		}
		d.audit(ctx, "user.organizer", "player", id, strconv.FormatBool(*body.IsOrganizer))
	}
	if body.ResetAvatar != nil && *body.ResetAvatar {
		if _, err := d.Queries.ResetPlayerAvatar(ctx, id); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not reset avatar")
			return
		}
		d.audit(ctx, "user.avatar_reset", "player", id, "")
	}
	if body.Banned != nil {
		reason := ""
		if body.BannedReason != nil {
			reason = strings.TrimSpace(*body.BannedReason)
		}
		if _, err := d.Queries.SetPlayerBanned(ctx, sqlc.SetPlayerBannedParams{ID: id, Banned: *body.Banned, BannedReason: reason}); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update ban status")
			return
		}
		if *body.Banned {
			_ = d.Sessions.DestroyAllForPlayer(ctx, id)
		}
		d.audit(ctx, "user.ban", "player", id, strconv.FormatBool(*body.Banned)+" "+reason)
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
	d.audit(r.Context(), "user.reset_sessions", "player", id, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// audit records a super-admin action. Best-effort: a logging failure must never
// block the action it describes.
func (d Deps) audit(ctx context.Context, action, targetType, targetID, detail string) {
	_ = d.Queries.InsertAdminAudit(ctx, sqlc.InsertAdminAuditParams{
		ID:         id.New("aud"),
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
	})
}

// queryInt parses a bounded non-negative integer query param with a default.
func queryInt(r *http.Request, key string, def, max int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	if n > max {
		return max
	}
	return n
}
