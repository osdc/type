package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/codelif/type/internal/auth"
	"github.com/codelif/type/internal/competition"
	"github.com/codelif/type/internal/db/sqlc"
)

// usernameRule is the human-readable constraint surfaced on validation failure.
const usernameRule = "username must be 3-30 characters: letters, digits, hyphen or underscore"

// maxAvatarDimension caps the width/height of a decoded avatar upload to bound
// the work done resizing it (decompression-bomb backstop).
const maxAvatarDimension = 4000

var usernameRe = regexp.MustCompile(`^[a-z0-9_-]{3,30}$`)

// reservedUsernames are handles that collide with routes or are otherwise unsafe
// to hand to a user.
var reservedUsernames = map[string]bool{
	"admin": true, "administrator": true, "api": true, "me": true,
	"settings": true, "organizer": true, "organizers": true, "u": true,
	"c": true, "join": true, "login": true, "logout": true, "auth": true,
	"root": true, "support": true, "help": true, "about": true, "null": true,
}

// normalizeUsername lower-cases, trims, and validates a username. It returns the
// canonical form and whether it is acceptable.
func normalizeUsername(raw string) (string, bool) {
	u := strings.ToLower(strings.TrimSpace(raw))
	if !usernameRe.MatchString(u) || reservedUsernames[u] {
		return "", false
	}
	return u, true
}

// isUniqueViolation reports whether err is a Postgres unique-constraint error.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// handleGetProfile returns a public profile by username. Banned users are hidden.
func (d Deps) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := d.Queries.GetPlayerByUsername(ctx, strings.ToLower(chi.URLParam(r, "username")))
	if err != nil || p.Banned {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
		return
	}
	hosted, _ := d.Queries.CountPublicCompetitionsHostedByGitHubID(ctx, p.GithubID)
	played, _ := d.Queries.CountEnrollmentsByPlayer(ctx, p.ID)

	rows, _ := d.Queries.ListPublicCompetitionsByGitHubID(ctx, p.GithubID)
	comps := make([]competition.FeedDTO, 0, len(rows))
	for _, row := range rows {
		comps = append(comps, competition.FeedDTO{
			ID: row.ID, Name: row.Name, Mode: row.Mode, Scoring: row.Scoring,
			Status: row.Status, JoinCode: row.JoinCode, OrganizerName: p.DisplayName,
			PlayerCount: int(row.PlayerCount), CreatedAt: row.CreatedAt,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"profile": map[string]any{
			"username":    p.Username,
			"displayName": p.DisplayName,
			"avatarUrl":   p.AvatarUrl,
			"isOrganizer": p.IsOrganizer,
			"createdAt":   p.CreatedAt.Format(time.RFC3339),
		},
		"competitionsHosted": hosted,
		"competitionsPlayed": played,
		"competitions":       comps,
	})
}

// handleUpdateProfile lets the authenticated player edit display name + username.
func (d Deps) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPlayer(r.Context())
	var body struct {
		DisplayName *string `json:"displayName"`
		Username    *string `json:"username"`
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
		if _, err := d.Queries.SetPlayerDisplayName(ctx, sqlc.SetPlayerDisplayNameParams{ID: p.ID, DisplayName: name}); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update display name")
			return
		}
	}
	if body.Username != nil {
		uname, ok := normalizeUsername(*body.Username)
		if !ok {
			writeError(w, http.StatusBadRequest, "VALIDATION", usernameRule)
			return
		}
		if _, err := d.Queries.SetPlayerUsername(ctx, sqlc.SetPlayerUsernameParams{ID: p.ID, Username: uname}); err != nil {
			if isUniqueViolation(err) {
				writeError(w, http.StatusConflict, "USERNAME_TAKEN", "username is taken")
				return
			}
			writeError(w, http.StatusInternalServerError, "INTERNAL", "could not update username")
			return
		}
	}

	updated, err := d.Queries.GetPlayer(ctx, p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not load profile")
		return
	}
	writeJSON(w, http.StatusOK, meProfile(updated))
}

// handleUploadAvatar accepts a multipart image, compresses it to a square JPEG on
// disk, and points the player's avatar at the local copy.
func (d Deps) handleUploadAvatar(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPlayer(r.Context())

	// Cap the request body before touching the multipart reader.
	r.Body = http.MaxBytesReader(w, r.Body, d.Cfg.MaxAvatarBytes+1024)
	file, _, err := r.FormFile("avatar")
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_UPLOAD", "expected an image in the 'avatar' field")
		return
	}
	defer file.Close()

	// Decode validates that the bytes really are an image, regardless of the
	// declared content type, then we normalize to a 256x256 JPEG.
	img, err := imaging.Decode(file, imaging.AutoOrientation(true))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_IMAGE", "could not read image (png/jpeg/webp only)")
		return
	}
	// Reject decompression bombs: the MaxBytesReader above caps the *compressed*
	// upload, but a few KB of crafted PNG can decode to a gigapixel buffer and OOM
	// the process. The decode has already allocated the pixel buffer, so this cap is
	// a backstop against further work (Fill) on absurd dimensions, not a full
	// defense — keep MaxAvatarBytes tight.
	if b := img.Bounds(); b.Dx() > maxAvatarDimension || b.Dy() > maxAvatarDimension {
		writeError(w, http.StatusBadRequest, "BAD_IMAGE", "image dimensions too large")
		return
	}
	square := imaging.Fill(img, 256, 256, imaging.Center, imaging.Lanczos)

	dir := filepath.Join(d.Cfg.UploadDir, "avatars")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not store avatar")
		return
	}
	// Filename derives from the trusted player ID, so there is no path traversal.
	dst := filepath.Join(dir, p.ID+".jpg")
	out, err := os.Create(dst)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not store avatar")
		return
	}
	if err := imaging.Encode(out, square, imaging.JPEG, imaging.JPEGQuality(82)); err != nil {
		_ = out.Close()
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not encode avatar")
		return
	}
	if err := out.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not store avatar")
		return
	}

	// Versioned URL busts the static cache after each upload.
	url := fmt.Sprintf("%s/uploads/avatars/%s.jpg?v=%d", d.Cfg.PublicBaseURL, p.ID, time.Now().Unix())
	updated, err := d.Queries.SetPlayerAvatar(r.Context(), sqlc.SetPlayerAvatarParams{ID: p.ID, AvatarUrl: url})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not save avatar")
		return
	}
	writeJSON(w, http.StatusOK, meProfile(updated))
}

// handleResetAvatar reverts a custom avatar back to the GitHub one.
func (d Deps) handleResetAvatar(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPlayer(r.Context())
	updated, err := d.Queries.ResetPlayerAvatar(r.Context(), p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not reset avatar")
		return
	}
	writeJSON(w, http.StatusOK, meProfile(updated))
}

// meProfile is the self-view returned after profile mutations.
func meProfile(p sqlc.Player) map[string]any {
	return map[string]any{
		"id":          p.ID,
		"login":       p.Login,
		"username":    p.Username,
		"displayName": p.DisplayName,
		"avatarUrl":   p.AvatarUrl,
		"isOrganizer": p.IsOrganizer,
	}
}
