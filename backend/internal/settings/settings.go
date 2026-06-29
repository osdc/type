// Package settings owns the global, admin-editable server settings. Values live
// in the server_settings key/value table and are cached in memory because they
// are read on hot paths (every /api/me, every organizer request). The cache is
// refreshed lazily on first read and written through on every Set.
package settings

import (
	"context"
	"errors"
	"sync"

	"github.com/codelif/type/internal/db/sqlc"
)

// Setting keys. These are the only keys the admin panel exposes.
const (
	KeyHostingLocked     = "hosting_locked"
	KeyPublicFeedEnabled = "public_feed_enabled"
	KeyLoginEnabled      = "login_enabled"
)

// Defaults applied when a key is missing from the store. Hosting is open by
// default (lock off); the admin can lock it to the organizer allowlist.
var defaults = map[string]string{
	KeyHostingLocked:     "false",
	KeyPublicFeedEnabled: "true",
	KeyLoginEnabled:      "true",
}

// Service reads and writes server settings with an in-memory cache.
type Service struct {
	q *sqlc.Queries

	mu     sync.RWMutex
	cache  map[string]string
	loaded bool
}

// NewService constructs the settings service.
func NewService(q *sqlc.Queries) *Service {
	return &Service{q: q, cache: map[string]string{}}
}

// ensureLoaded populates the cache from the DB on first use.
func (s *Service) ensureLoaded(ctx context.Context) error {
	s.mu.RLock()
	loaded := s.loaded
	s.mu.RUnlock()
	if loaded {
		return nil
	}
	rows, err := s.q.ListSettings(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	for _, r := range rows {
		s.cache[r.Key] = r.Value
	}
	s.loaded = true
	s.mu.Unlock()
	return nil
}

// get returns the raw string value for key, falling back to the registered
// default. Read failures fall back to defaults so a transient DB hiccup never
// silently flips a security-relevant flag.
func (s *Service) get(ctx context.Context, key string) string {
	if err := s.ensureLoaded(ctx); err != nil {
		return defaults[key]
	}
	s.mu.RLock()
	v, ok := s.cache[key]
	s.mu.RUnlock()
	if !ok {
		return defaults[key]
	}
	return v
}

// Bool returns a boolean setting (true unless explicitly stored as "false").
func (s *Service) Bool(ctx context.Context, key string) bool {
	return s.get(ctx, key) != "false"
}

// HostingLocked reports whether hosting is restricted to admin-granted
// organizers. When false (the default), any authenticated user can host.
func (s *Service) HostingLocked(ctx context.Context) bool {
	return s.Bool(ctx, KeyHostingLocked)
}

// PublicFeedEnabled reports whether the public discovery feed is shown.
func (s *Service) PublicFeedEnabled(ctx context.Context) bool {
	return s.Bool(ctx, KeyPublicFeedEnabled)
}

// LoginEnabled reports whether new logins are accepted.
func (s *Service) LoginEnabled(ctx context.Context) bool {
	return s.Bool(ctx, KeyLoginEnabled)
}

// All returns every known setting as a bool map (with defaults applied).
func (s *Service) All(ctx context.Context) map[string]bool {
	return map[string]bool{
		KeyHostingLocked:     s.Bool(ctx, KeyHostingLocked),
		KeyPublicFeedEnabled: s.Bool(ctx, KeyPublicFeedEnabled),
		KeyLoginEnabled:      s.Bool(ctx, KeyLoginEnabled),
	}
}

// ErrUnknownKey is returned when an unrecognized setting key is written.
var ErrUnknownKey = errors.New("unknown setting key")

// SetBool persists a boolean setting and updates the cache.
func (s *Service) SetBool(ctx context.Context, key string, val bool) error {
	if _, ok := defaults[key]; !ok {
		return ErrUnknownKey
	}
	str := "false"
	if val {
		str = "true"
	}
	if err := s.q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: key, Value: str}); err != nil {
		return err
	}
	s.mu.Lock()
	s.cache[key] = str
	s.mu.Unlock()
	return nil
}
