// Package redisclient wraps go-redis with construction from a URL and shared key
// builders for the live-state layout (sessions, ledger, aggregates, leaderboard,
// heats). Centralizing key names keeps producers and consumers in sync.
package redisclient

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// New parses a redis:// URL and returns a connected client, verified by a ping.
func New(ctx context.Context, url string) (*redis.Client, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	client := redis.NewClient(opt)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return client, nil
}

// Key builders for the layout defined in the design spec (§11). All callers must
// use these rather than formatting strings inline.

// SessionKey maps an opaque session token to a player id.
func SessionKey(token string) string { return "sess:" + token }

// PlayerSessionsKey holds the set of active session tokens for a player, so an
// admin can force-logout every session a user holds.
func PlayerSessionsKey(playerID string) string { return "player_sess:" + playerID }

// AdminSessionKey marks an opaque admin session token as valid.
func AdminSessionKey(token string) string { return "admin_sess:" + token }

// EnrollKey holds the per-enrollment credit ledger hash.
func EnrollKey(compID, playerID string) string {
	return fmt.Sprintf("enroll:%s:%s", compID, playerID)
}

// AggKey holds a player's running aggregate inputs for a competition.
func AggKey(compID, playerID string) string {
	return fmt.Sprintf("comp:%s:agg:%s", compID, playerID)
}

// BoardKey is the competition leaderboard sorted set.
func BoardKey(compID string) string { return fmt.Sprintf("comp:%s:board", compID) }

// LeaderboardKey caches the rendered default top-N leaderboard for a competition
// (a short-lived cache of the read path, busted on every Recompute).
func LeaderboardKey(compID string) string { return fmt.Sprintf("comp:%s:lb", compID) }

// HeatOpenKey points at the current open heat for matchmaking.
func HeatOpenKey(compID string) string { return fmt.Sprintf("heat:open:%s", compID) }

// HeatMetaKey holds a heat's metadata hash.
func HeatMetaKey(heatID string) string { return fmt.Sprintf("heat:%s:meta", heatID) }

// HeatPlayersKey is the set of player ids in a heat.
func HeatPlayersKey(heatID string) string { return fmt.Sprintf("heat:%s:players", heatID) }

// HeatPosKey holds live position/wpm per player in a heat.
func HeatPosKey(heatID string) string { return fmt.Sprintf("heat:%s:pos", heatID) }

// HeatChannel is the pub/sub channel for live ticks within a heat.
func HeatChannel(heatID string) string { return fmt.Sprintf("heat:%s", heatID) }
