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

	"github.com/osdc/type/internal/redisclient"
)

// SessionCookie is the name of the cookie carrying the session token.
const SessionCookie = "type_session"

// AdminCookie is the name of the cookie carrying the super-admin session token.
const AdminCookie = "type_admin_session"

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

// Create stores a new session for playerID and returns the opaque token. The
// token is also added to the player's session set so an admin can revoke every
// session a user holds at once.
func (s *Sessions) Create(ctx context.Context, playerID string) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	if err := s.rdb.Set(ctx, redisclient.SessionKey(token), playerID, s.ttl).Err(); err != nil {
		return "", err
	}
	setKey := redisclient.PlayerSessionsKey(playerID)
	if err := s.rdb.SAdd(ctx, setKey, token).Err(); err != nil {
		_ = s.rdb.Del(ctx, redisclient.SessionKey(token)).Err()
		return "", err
	}
	if err := s.rdb.Expire(ctx, setKey, s.ttl).Err(); err != nil {
		_ = s.rdb.Del(ctx, redisclient.SessionKey(token), setKey).Err()
		return "", err
	}
	return token, nil
}

// DestroyAllForPlayer revokes every active session for a player (admin
// force-logout / ban enforcement).
func (s *Sessions) DestroyAllForPlayer(ctx context.Context, playerID string) error {
	setKey := redisclient.PlayerSessionsKey(playerID)
	tokens, err := s.rdb.SMembers(ctx, setKey).Result()
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(tokens)+1)
	for _, t := range tokens {
		keys = append(keys, redisclient.SessionKey(t))
	}
	keys = append(keys, setKey)
	return s.rdb.Del(ctx, keys...).Err()
}

// CreateAdmin issues an opaque super-admin session token.
func (s *Sessions) CreateAdmin(ctx context.Context) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	if err := s.rdb.Set(ctx, redisclient.AdminSessionKey(token), "1", s.ttl).Err(); err != nil {
		return "", err
	}
	return token, nil
}

// ResolveAdmin reports whether an admin session token is valid, refreshing TTL.
func (s *Sessions) ResolveAdmin(ctx context.Context, token string) bool {
	if token == "" {
		return false
	}
	key := redisclient.AdminSessionKey(token)
	if err := s.rdb.Get(ctx, key).Err(); err != nil {
		return false
	}
	_ = s.rdb.Expire(ctx, key, s.ttl).Err()
	return true
}

// DestroyAdmin removes an admin session.
func (s *Sessions) DestroyAdmin(ctx context.Context, token string) error {
	return s.rdb.Del(ctx, redisclient.AdminSessionKey(token)).Err()
}

// SetAdminCookie writes the admin session cookie on the response.
func (s *Sessions) SetAdminCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     AdminCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secure,
		// Strict: the admin panel is only ever reached same-site, so the cookie
		// never needs to ride along on a cross-site navigation. This closes the
		// CSRF window on privileged admin actions.
		SameSite: http.SameSiteStrictMode,
		Expires:  time.Now().Add(s.ttl),
	})
}

// ClearAdminCookie expires the admin session cookie.
func (s *Sessions) ClearAdminCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     AdminCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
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
	_ = s.rdb.Expire(ctx, redisclient.PlayerSessionsKey(playerID), s.ttl).Err()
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
