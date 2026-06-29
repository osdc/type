// Package leaderboard recomputes a player's aggregate standing after each commit
// and serves the competition leaderboard. Postgres holds the authoritative
// aggregate (recomputed from committed attempts); Redis mirrors the live board
// (design spec §5, §11).
package leaderboard

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/redisclient"
	"github.com/codelif/type/internal/scoring"
)

// Service owns aggregation and leaderboard reads.
type Service struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
	rdb  *redis.Client
}

// NewService constructs the leaderboard service.
func NewService(pool *pgxpool.Pool, q *sqlc.Queries, rdb *redis.Client) *Service {
	return &Service{pool: pool, q: q, rdb: rdb}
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

// List returns the ordered leaderboard for a competition.
func (s *Service) List(ctx context.Context, compID string, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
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
