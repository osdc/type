// Package leaderboard recomputes a player's aggregate standing after each commit
// and serves the competition leaderboard. Postgres holds the authoritative
// aggregate (recomputed from committed attempts); Redis mirrors the live board
// (design spec §5, §11).
package leaderboard

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/redisclient"
	"github.com/osdc/type/internal/scoring"
)

const (
	// defaultLimit is the top-N served by the public leaderboard endpoint and the
	// only size that is cached (a single key per competition keeps invalidation a
	// one-shot DEL).
	defaultLimit = 100
	// defaultCacheTTL bounds how long a stale player display field (name/username/
	// avatar) can linger on the board; score/order changes are busted immediately
	// by Recompute, so this only governs cosmetic, non-ordering staleness.
	defaultCacheTTL = 2 * time.Second
)

// Service owns aggregation and leaderboard reads.
type Service struct {
	pool     *pgxpool.Pool
	q        *sqlc.Queries
	rdb      *redis.Client
	cacheTTL time.Duration
	sf       singleflight.Group
}

// NewService constructs the leaderboard service.
func NewService(pool *pgxpool.Pool, q *sqlc.Queries, rdb *redis.Client) *Service {
	return &Service{pool: pool, q: q, rdb: rdb, cacheTTL: defaultCacheTTL}
}

// SetCacheTTL overrides the leaderboard read-cache TTL. Intended to be called once
// at startup; a non-positive duration is ignored (keeps the default).
func (s *Service) SetCacheTTL(d time.Duration) {
	if d > 0 {
		s.cacheTTL = d
	}
}

// Recompute recalculates a player's aggregate from their committed attempts and
// updates Postgres + the Redis board. Implements run.Aggregator.
func (s *Service) Recompute(ctx context.Context, comp sqlc.Competition, enrollmentID, playerID, _ string) error {
	attempts, err := s.q.ListCommittedAttempts(ctx, enrollmentID)
	if err != nil {
		return err
	}

	scores := make([]float64, 0, len(attempts))
	accs := make([]float64, 0, len(attempts))
	for _, a := range attempts {
		scores = append(scores, deref(a.Score))
		accs = append(accs, deref(a.Accuracy))
	}

	agg, aggAcc, qualified := scoring.Aggregate(scores, accs, comp.Scoring, int(comp.MinAttemptsToQualify))

	if err := s.q.UpdateEnrollmentAggregate(ctx, sqlc.UpdateEnrollmentAggregateParams{
		ID: enrollmentID, AggScore: agg, AggAccuracy: aggAcc, Qualified: qualified,
	}); err != nil {
		return err
	}

	s.mirror(ctx, comp.ID, playerID, scores, accs, agg, qualified)
	// Bust the cached leaderboard: Recompute is the only path that reorders the
	// board, so the next read repopulates with the fresh standing.
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, redisclient.LeaderboardKey(comp.ID)).Err()
	}
	return nil
}

// Entry is one leaderboard row.
type Entry struct {
	Rank      int     `json:"rank"`
	PlayerID  string  `json:"playerId"`
	Name      string  `json:"name"`
	Username  string  `json:"username"`
	AvatarURL string  `json:"avatarUrl"`
	Score     float64 `json:"score"`
	Accuracy  float64 `json:"accuracy"`
	Attempts  int     `json:"attempts"`
}

// List returns the ordered leaderboard for a competition. The default top-N read
// (the hot, polled endpoint path) is served from a short-TTL Redis cache; other
// sizes and the no-Redis case go straight to Postgres.
func (s *Service) List(ctx context.Context, compID string, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 1000 {
		limit = defaultLimit
	}
	if s.rdb == nil || limit != defaultLimit {
		return s.queryEntries(ctx, compID, limit)
	}

	key := redisclient.LeaderboardKey(compID)
	if blob, err := s.rdb.Get(ctx, key).Bytes(); err == nil {
		var out []Entry
		if json.Unmarshal(blob, &out) == nil {
			return out, nil
		}
	}

	// Miss: collapse concurrent loads for the same competition (which spike right
	// after a Recompute busts the key) into a single Postgres query, then cache.
	v, err, _ := s.sf.Do(compID, func() (any, error) {
		entries, err := s.queryEntries(ctx, compID, limit)
		if err != nil {
			return nil, err
		}
		if blob, mErr := json.Marshal(entries); mErr == nil {
			_ = s.rdb.Set(ctx, key, blob, s.cacheTTL).Err()
		}
		return entries, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]Entry), nil
}

// queryEntries runs the authoritative leaderboard query and maps rows to Entry.
func (s *Service) queryEntries(ctx context.Context, compID string, limit int) ([]Entry, error) {
	rows, err := s.q.ListLeaderboard(ctx, sqlc.ListLeaderboardParams{
		CompetitionID: compID, Limit: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(rows))
	for i, r := range rows {
		out = append(out, Entry{
			Rank: i + 1, PlayerID: r.PlayerID, Name: r.DisplayName, Username: r.Username, AvatarURL: r.AvatarUrl,
			Score: r.AggScore, Accuracy: r.AggAccuracy, Attempts: int(r.CreditsUsed),
		})
	}
	return out, nil
}

// mirror writes the running aggregate inputs and board score to Redis.
func (s *Service) mirror(ctx context.Context, compID, playerID string, scores, accs []float64, agg float64, qualified bool) {
	if s.rdb == nil {
		return
	}
	var sum, best, accSum float64
	for _, sc := range scores {
		sum += sc
		if sc > best {
			best = sc
		}
	}
	for _, a := range accs {
		accSum += a
	}
	pipe := s.rdb.Pipeline()
	pipe.HSet(ctx, redisclient.AggKey(compID, playerID), map[string]any{
		"sum": sum, "count": len(scores), "best": best, "accSum": accSum,
	})
	if qualified {
		pipe.ZAdd(ctx, redisclient.BoardKey(compID), redis.Z{Score: agg, Member: playerID})
	} else {
		pipe.ZRem(ctx, redisclient.BoardKey(compID), playerID)
	}
	_, _ = pipe.Exec(ctx)
}

func deref(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}
