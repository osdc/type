// Command server is the API + WebSocket gateway for the typing competition
// platform. It owns the prompt, the clock, and the score; every byte from a
// client is treated as hostile.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/osdc/type/internal/analytics"
	"github.com/osdc/type/internal/api"
	"github.com/osdc/type/internal/audit"
	"github.com/osdc/type/internal/auth"
	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/config"
	"github.com/osdc/type/internal/db"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/enrollment"
	"github.com/osdc/type/internal/leaderboard"
	"github.com/osdc/type/internal/prompt"
	"github.com/osdc/type/internal/redisclient"
	"github.com/osdc/type/internal/review"
	"github.com/osdc/type/internal/run"
	"github.com/osdc/type/internal/settings"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[type] ")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pool.Close()
	log.Print("connected to postgres")

	rdb, err := redisclient.New(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	defer rdb.Close()
	log.Print("connected to redis")

	if !cfg.OAuthConfigured() {
		log.Print("warning: GitHub OAuth not configured (set GITHUB_CLIENT_ID/SECRET)")
	}
	if cfg.DevAuth {
		log.Print("WARNING: DEV_AUTH enabled — /auth/dev-login mints sessions with NO credentials. Never enable this in production.")
	}

	// Wire auth: queries -> sessions -> service -> GitHub OAuth handler.
	queries := sqlc.New(pool)
	sessions := auth.NewSessions(rdb, cfg.SessionTTL, cfg.CookieSecure)
	authSvc := auth.NewService(queries, sessions)
	githubAuth := auth.NewGitHubAuth(
		cfg.GitHubClientID, cfg.GitHubSecret,
		cfg.PublicBaseURL, cfg.FrontendURL,
		authSvc, sessions,
	)

	settingsSvc := settings.NewService(queries)

	// New logins are gated by the admin maintenance toggle.
	githubAuth.SetLoginGate(settingsSvc.LoginEnabled)

	compSvc := competition.NewService(queries)
	promptSvc := prompt.NewService(queries)
	enrollSvc := enrollment.NewService(pool, queries, rdb)
	auditSvc := audit.NewService(queries)
	analyticsSvc := analytics.NewService(queries, auditSvc)

	// Lifecycle scheduler: auto-open/close timed competitions.
	scheduler := competition.NewScheduler(queries, compSvc, 5*time.Second)
	go scheduler.Run(ctx)

	leaderboardSvc := leaderboard.NewService(pool, queries, rdb)
	leaderboardSvc.SetCacheTTL(cfg.LeaderboardCacheTTL)

	// Run engine (individual mode) with leaderboard aggregation on commit.
	wsOrigins := originHosts(cfg.FrontendURL, cfg.PublicBaseURL)
	runEngine := run.NewEngine(compSvc, enrollSvc, promptSvc, auditSvc, queries, leaderboardSvc, wsOrigins)

	reviewSvc := review.NewService(queries, auditSvc, leaderboardSvc)

	if cfg.AdminConfigured() {
		log.Printf("super-admin panel enabled (user %q)", cfg.AdminUser)
	} else {
		log.Print("super-admin panel disabled (set ADMIN_PASSWORD to enable)")
	}

	handler := api.NewRouter(api.Deps{
		Cfg:          cfg,
		Auth:         authSvc,
		Sessions:     sessions,
		GitHub:       githubAuth,
		Competitions: compSvc,
		Enroll:       enrollSvc,
		Run:          runEngine,
		Leaderboard:  leaderboardSvc,
		Review:       reviewSvc,
		Settings:     settingsSvc,
		Analytics:    analyticsSvc,
		Queries:      queries,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       35 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Print("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	_ = os.Stdout.Sync()
}

// originHosts extracts host[:port] values from URLs for WebSocket origin checks.
func originHosts(urls ...string) []string {
	hosts := make([]string, 0, len(urls))
	for _, raw := range urls {
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			hosts = append(hosts, u.Host)
		}
	}
	return hosts
}
