// Package auth handles GitHub OAuth login and opaque session tokens stored in
// Redis. A session maps an unguessable token (delivered as an httpOnly cookie)
// to a player id; the player row carries the GitHub identity used to resolve the
// organizer role on demand.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/codelif/type/internal/redisclient"
)

// SessionCookie is the name of the cookie carrying the session token.
const SessionCookie = "type_session"

// ErrNoSession is returned when no valid session is found.
var ErrNoSession = errors.New("no session")

// Sessions issues and resolves session tokens backed by Redis.
type Sessions struct {
	rdb    *redis.Client
	ttl    time.Duration
	secure bool
}

// NewSessions constructs a session manager. secure controls the cookie Secure
// flag (false for local http development).
func NewSessions(rdb *redis.Client, ttl time.Duration, secure bool) *Sessions {
	return &Sessions{rdb: rdb, ttl: ttl, secure: secure}
}

// Create stores a new session for playerID and returns the opaque token.
func (s *Sessions) Create(ctx context.Context, playerID string) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	if err := s.rdb.Set(ctx, redisclient.SessionKey(token), playerID, s.ttl).Err(); err != nil {
		return "", err
	}
	return token, nil
}

// Resolve looks up the player id for a token, refreshing its TTL.
func (s *Sessions) Resolve(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", ErrNoSession
	}
	key := redisclient.SessionKey(token)
	playerID, err := s.rdb.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrNoSession
	}
	if err != nil {
		return "", err
	}
	// Sliding expiration: extend the session on use.
	_ = s.rdb.Expire(ctx, key, s.ttl).Err()
	return playerID, nil
}

// Destroy removes a session.
func (s *Sessions) Destroy(ctx context.Context, token string) error {
	return s.rdb.Del(ctx, redisclient.SessionKey(token)).Err()
}

// SetCookie writes the session cookie on the response.
func (s *Sessions) SetCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(s.ttl),
	})
}

// ClearCookie expires the session cookie on the response.
func (s *Sessions) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
