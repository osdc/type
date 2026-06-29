package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/id"
)

// Service ties sessions to the player/organizer persistence layer and exposes
// middleware. It is the single entry point the API package uses for auth.
type Service struct {
	q        *sqlc.Queries
	sessions *Sessions
}

// NewService constructs the auth service.
func NewService(q *sqlc.Queries, sessions *Sessions) *Service {
	return &Service{q: q, sessions: sessions}
}

// upsertPlayerFromGitHub creates or updates a player row from a GitHub profile.
func (s *Service) upsertPlayerFromGitHub(ctx context.Context, gh githubUser) (sqlc.Player, error) {
	display := gh.Name
	if display == "" {
		display = gh.Login
	}
	return s.q.UpsertPlayer(ctx, sqlc.UpsertPlayerParams{
		ID:          id.New(id.Player),
		GithubID:    gh.ID,
		Login:       gh.Login,
		DisplayName: display,
		AvatarUrl:   gh.AvatarURL,
	})
}

// OrganizerFor returns the organizer record for a player, creating it on first
// use. The organizer is keyed by the same GitHub identity as the player.
func (s *Service) OrganizerFor(ctx context.Context, p sqlc.Player) (sqlc.Organizer, error) {
	org, err := s.q.GetOrganizerByGitHubID(ctx, p.GithubID)
	if err == nil {
		return org, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Organizer{}, err
	}
	return s.q.UpsertOrganizer(ctx, sqlc.UpsertOrganizerParams{
		ID:       id.New(id.Organizer),
		GithubID: p.GithubID,
		Name:     p.DisplayName,
	})
}

// DevLogin is a development-only helper that logs in a fixed synthetic player
// without GitHub, so the API can be exercised without a browser OAuth round-trip.
// It must only be mounted when config.DevAuth is enabled.
func (s *Service) DevLogin(w http.ResponseWriter, r *http.Request) {
	player, err := s.q.UpsertPlayer(r.Context(), sqlc.UpsertPlayerParams{
		ID:          id.New(id.Player),
		GithubID:    1, // reserved synthetic dev identity
		Login:       "devuser",
		DisplayName: "Dev User",
		AvatarUrl:   "",
	})
	if err != nil {
		http.Error(w, `{"error":"DEV_LOGIN_FAILED"}`, http.StatusInternalServerError)
		return
	}
	token, err := s.sessions.Create(r.Context(), player.ID)
	if err != nil {
		http.Error(w, `{"error":"SESSION_FAILED"}`, http.StatusInternalServerError)
		return
	}
	s.sessions.SetCookie(w, token)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true,"player":"` + player.ID + `"}`))
}

// Middleware resolves a session (if present) and attaches the player to the
// context. It never rejects; use RequireAuth to enforce authentication.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := tokenFromRequest(r)
		playerID, err := s.sessions.Resolve(r.Context(), token)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		player, err := s.q.GetPlayer(r.Context(), playerID)
		if err != nil {
			// Session points at a missing player; treat as logged out.
			next.ServeHTTP(w, r)
			return
		}
		if player.Banned {
			// Banned players are locked out: behave as if logged out.
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(withPlayer(r.Context(), player)))
	})
}

// RequireAuth rejects requests without an authenticated player.
func (s *Service) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := PlayerFrom(r.Context()); !ok {
			http.Error(w, `{"error":"UNAUTHENTICATED"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
