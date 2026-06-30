// Package config loads runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration for the server.
type Config struct {
	Port           string
	PublicBaseURL  string
	FrontendURL    string
	DatabaseURL    string
	RedisURL       string
	SessionTTL     time.Duration
	CookieSecure   bool
	GitHubClientID string
	GitHubSecret   string
	DevAuth        bool
	AdminUser      string
	AdminPassword  string
	UploadDir      string
	MaxAvatarBytes int64
}

// Load reads configuration from environment variables, applying defaults for
// local development. It returns an error only for values that have no safe
// default (currently none — OAuth creds are validated lazily by the auth flow).
func Load() (*Config, error) {
	loadDotenv()

	c := &Config{
		Port:           env("PORT", "8080"),
		PublicBaseURL:  env("PUBLIC_BASE_URL", "http://localhost:8080"),
		FrontendURL:    env("FRONTEND_URL", "http://localhost:5173"),
		DatabaseURL:    env("DATABASE_URL", "postgres://type:type@localhost:5432/type?sslmode=disable"),
		RedisURL:       env("REDIS_URL", "redis://localhost:6379/0"),
		GitHubClientID: env("GITHUB_CLIENT_ID", ""),
		GitHubSecret:   env("GITHUB_CLIENT_SECRET", ""),
		DevAuth:        env("DEV_AUTH", "") == "true",
		AdminUser:      env("ADMIN_USER", "admin"),
		AdminPassword:  env("ADMIN_PASSWORD", ""),
		UploadDir:      env("UPLOAD_DIR", "./data/uploads"),
	}

	hours, err := strconv.Atoi(env("SESSION_TTL_HOURS", "168"))
	if err != nil {
		return nil, fmt.Errorf("invalid SESSION_TTL_HOURS: %w", err)
	}
	c.SessionTTL = time.Duration(hours) * time.Hour
	if raw := os.Getenv("COOKIE_SECURE"); raw != "" {
		secure, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid COOKIE_SECURE: %w", err)
		}
		c.CookieSecure = secure
	} else {
		c.CookieSecure = c.IsProduction()
	}

	mb, err := strconv.Atoi(env("MAX_AVATAR_MB", "5"))
	if err != nil {
		return nil, fmt.Errorf("invalid MAX_AVATAR_MB: %w", err)
	}
	c.MaxAvatarBytes = int64(mb) << 20

	// Refuse to boot with the auth bypass enabled in production. The dev-login
	// endpoint mints a session for a synthetic user with no credentials; an https
	// PublicBaseURL is our signal that this is a real deployment.
	if c.DevAuth && c.IsProduction() {
		return nil, fmt.Errorf("DEV_AUTH=true is not allowed when PUBLIC_BASE_URL is https (%q): the dev-login bypass must never be exposed in production", c.PublicBaseURL)
	}

	return c, nil
}

// IsProduction reports whether the server looks like a real deployment (served
// over https), as opposed to local development over http.
func (c *Config) IsProduction() bool {
	return strings.HasPrefix(c.PublicBaseURL, "https://")
}

// OAuthConfigured reports whether GitHub OAuth credentials are present.
func (c *Config) OAuthConfigured() bool {
	return c.GitHubClientID != "" && c.GitHubSecret != ""
}

// AdminConfigured reports whether the super-admin panel is enabled (a password
// must be set; the panel is disabled otherwise).
func (c *Config) AdminConfigured() bool {
	return c.AdminPassword != ""
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
