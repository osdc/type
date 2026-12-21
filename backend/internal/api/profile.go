package api

import (
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/disintegration/imaging"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/osdc/type/internal/auth"
	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/db/sqlc"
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
	stats, err := d.Queries.GetPublicPlayerAttemptStats(ctx, p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "profile statistics unavailable")
		return
	}
	recent, err := d.Queries.ListRecentPublicPlayerAttempts(ctx, sqlc.ListRecentPublicPlayerAttemptsParams{
		PlayerID: p.ID, Limit: 10,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "profile history unavailable")
		return
	}

	rows, _ := d.Queries.ListPublicCompetitionsByGitHubID(ctx, p.GithubID)
	comps := make([]competition.FeedDTO, 0, len(rows))
	for _, row := range rows {
		comps = append(comps, competition.FeedDTO{
			ID: row.ID, Name: row.Name, Mode: row.Mode, Scoring: row.Scoring,
			Status: row.Status, JoinCode: row.JoinCode, OrganizerName: p.DisplayName,
			PlayerCount: int(row.PlayerCount), CreatedAt: row.CreatedAt,
		})
	}
	results := make([]map[string]any, 0, len(recent))
	for _, row := range recent {
		committedAt := ""
		if row.CommittedAt != nil {
			committedAt = row.CommittedAt.Format(time.RFC3339)
		}
		results = append(results, map[string]any{
			"competitionName": row.CompetitionName,
			"joinCode":        row.JoinCode,
			"wpm":             valueOrZero(row.Wpm),
			"accuracy":        valueOrZero(row.Accuracy),
			"score":           valueOrZero(row.Score),
			"committedAt":     committedAt,
		})
	}

	bestRows, _ := d.Queries.ListPracticeBests(ctx, p.ID)
	recentRows, _ := d.Queries.ListRecentPracticeRuns(ctx, sqlc.ListRecentPracticeRunsParams{PlayerID: p.ID, Limit: 10})
	bests := make([]map[string]any, 0, len(bestRows))
	for _, r := range bestRows {
		bests = append(bests, practiceRunJSON(r.ID, r.LengthType, r.LengthValue, r.Wpm, r.Accuracy, r.CreatedAt))
	}
	recentPractice := make([]map[string]any, 0, len(recentRows))
	for _, r := range recentRows {
		recentPractice = append(recentPractice, practiceRunJSON(r.ID, r.LengthType, r.LengthValue, r.Wpm, r.Accuracy, r.CreatedAt))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"practice": map[string]any{"bests": bests, "recent": recentPractice},
		"profile": map[string]any{
			"username":    p.Username,
			"displayName": p.DisplayName,
			"avatarUrl":   p.AvatarUrl,
			"isOrganizer": p.IsOrganizer,
			"createdAt":   p.CreatedAt.Format(time.RFC3339),
		},
		"competitionsHosted": hosted,
		"competitionsPlayed": int(stats.CompetitionsPlayed),
		"stats": map[string]any{
			"totalRuns":   int(stats.TotalRuns),
			"avgWpm":      stats.AvgWpm,
			"avgAccuracy": stats.AvgAccuracy,
			"bestWpm":     stats.BestWpm,
		},
		"recentAttempts": results,
		"competitions":   comps,
	})
}

func valueOrZero(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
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

	cfg, _, err := image.DecodeConfig(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_IMAGE", "could not read image (png/jpeg/webp only)")
		return
	}
	if cfg.Width > maxAvatarDimension || cfg.Height > maxAvatarDimension {
		writeError(w, http.StatusBadRequest, "BAD_IMAGE", "image dimensions too large")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_IMAGE", "could not read image")
		return
	}

	// Decode validates that the bytes really are an image, regardless of the
	// declared content type, then we normalize to a 256x256 JPEG.
	img, err := imaging.Decode(file, imaging.AutoOrientation(true))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_IMAGE", "could not read image (png/jpeg/webp only)")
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
