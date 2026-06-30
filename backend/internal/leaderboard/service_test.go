package leaderboard

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/config"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/enrollment"
	"github.com/osdc/type/internal/id"
)

type env struct {
	q      *sqlc.Queries
	enroll *enrollment.Service
	svc    *Service
}

func setup(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	dsn := config.DatabaseDSN()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres not reachable; skipping leaderboard test")
	}
	rurl := os.Getenv("REDIS_URL")
	if rurl == "" {
		rurl = "redis://localhost:6379/0"
	}
	opt, _ := redis.ParseURL(rurl)
	rdb := redis.NewClient(opt)
	if rdb.Ping(ctx).Err() != nil {
		t.Skip("redis not reachable; skipping leaderboard test")
	}
	q := sqlc.New(pool)
	return &env{q: q, enroll: enrollment.NewService(pool, q, rdb), svc: NewService(pool, q, rdb)}
}

func (e *env) comp(t *testing.T, scoring string, minQ int) sqlc.Competition {
	t.Helper()
	ctx := context.Background()
	gh := time.Now().UnixNano()
	org, _ := e.q.UpsertOrganizer(ctx, sqlc.UpsertOrganizerParams{ID: id.New(id.Organizer), GithubID: gh, Name: "O"})
	opens := time.Now().Add(-time.Hour)
	closes := time.Now().Add(time.Hour)
	comp, err := e.q.CreateCompetition(ctx, sqlc.CreateCompetitionParams{
		ID: id.New(id.Competition), OrganizerID: org.ID, Name: "C",
		Mode: competition.ModeIndividual, AttemptsN: 5, Scoring: scoring,
		MinAttemptsToQualify: int32(minQ), PromptLanguage: "english-1k",
		PromptLengthType: "words", PromptLengthValue: 10, AccuracyFloor: 0.9, AbandonRefundCap: 2,
		TimingType: competition.TimingWindow, OpensAt: &opens, ClosesAt: &closes,
		JoinCode: id.JoinCode(), Status: competition.StatusOpen, Visibility: competition.VisibilityUnlisted,
	})
	if err != nil {
		t.Fatal(err)
	}
	return comp
}

func (e *env) player(t *testing.T, name string) string {
	t.Helper()
	gh := time.Now().UnixNano() + int64(len(name))
	p, err := e.q.UpsertPlayer(context.Background(), sqlc.UpsertPlayerParams{
		ID: id.New(id.Player), GithubID: gh, Login: fmt.Sprintf("%s%d", name, gh), DisplayName: name,
	})
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

// runAttempt reserves and commits one attempt with the given score/accuracy, then
// recomputes the aggregate.
func (e *env) runAttempt(t *testing.T, comp sqlc.Competition, playerID, key string, score, acc float64) {
	t.Helper()
	ctx := context.Background()
	res, err := e.enroll.Reserve(ctx, comp, playerID, key)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	verdict := "accepted"
	if _, err := e.enroll.Commit(ctx, res.Attempt.ID, enrollment.CommitData{
		Score: &score, Accuracy: &acc, Verdict: &verdict,
	}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := e.svc.Recompute(ctx, comp, res.Enrollment.ID, playerID, "n"); err != nil {
		t.Fatalf("recompute: %v", err)
	}
}

func TestLeaderboardBestOfN(t *testing.T) {
	e := setup(t)
	comp := e.comp(t, competition.ScoringBest, 1)
	p1 := e.player(t, "alice")
	p2 := e.player(t, "bob")

	// alice: 40 then 70 (best 70). bob: 60.
	e.runAttempt(t, comp, p1, "a1", 40, 0.95)
	e.runAttempt(t, comp, p1, "a2", 70, 0.93)
	e.runAttempt(t, comp, p2, "b1", 60, 0.99)

	board, err := e.svc.List(context.Background(), comp.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(board) != 2 {
		t.Fatalf("board size = %d, want 2", len(board))
	}
	if board[0].PlayerID != p1 || board[0].Score != 70 {
		t.Fatalf("rank1 = %+v, want alice@70", board[0])
	}
	if board[1].PlayerID != p2 {
		t.Fatalf("rank2 = %+v, want bob", board[1])
	}
}

func TestLeaderboardTieBreakByAccuracy(t *testing.T) {
	e := setup(t)
	comp := e.comp(t, competition.ScoringBest, 1)
	p1 := e.player(t, "carol")
	p2 := e.player(t, "dave")

	// Equal score 50; carol has higher accuracy -> ranks first.
	e.runAttempt(t, comp, p1, "c1", 50, 0.97)
	e.runAttempt(t, comp, p2, "d1", 50, 0.91)

	board, _ := e.svc.List(context.Background(), comp.ID, 10)
	if len(board) != 2 || board[0].PlayerID != p1 {
		t.Fatalf("tie-break failed: %+v", board)
	}
}

func TestLeaderboardCacheServesStaleThenBustsOnRecompute(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	comp := e.comp(t, competition.ScoringBest, 1)
	p1 := e.player(t, "frank")

	// Commit one attempt (score 50) and settle the board.
	res, err := e.enroll.Reserve(ctx, comp, p1, "f1")
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	score, acc, verdict := 50.0, 0.95, "accepted"
	if _, err := e.enroll.Commit(ctx, res.Attempt.ID, enrollment.CommitData{Score: &score, Accuracy: &acc, Verdict: &verdict}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := e.svc.Recompute(ctx, comp, res.Enrollment.ID, p1, "n"); err != nil {
		t.Fatalf("recompute: %v", err)
	}

	// Prime the cache via the default (cached) limit.
	if board, _ := e.svc.List(ctx, comp.ID, defaultLimit); len(board) != 1 || board[0].Score != 50 {
		t.Fatalf("prime: %+v", board)
	}

	// Mutate the authoritative row directly (no Recompute, so no bust).
	if err := e.q.UpdateEnrollmentAggregate(ctx, sqlc.UpdateEnrollmentAggregateParams{
		ID: res.Enrollment.ID, AggScore: 999, AggAccuracy: 0.5, Qualified: true,
	}); err != nil {
		t.Fatalf("direct update: %v", err)
	}

	// Within the TTL the default read is still served from cache (old value)...
	if board, _ := e.svc.List(ctx, comp.ID, defaultLimit); board[0].Score != 50 {
		t.Fatalf("cached read = %v, want stale 50", board[0].Score)
	}
	// ...while a non-default limit bypasses the cache and sees the live row.
	if board, _ := e.svc.List(ctx, comp.ID, 10); board[0].Score != 999 {
		t.Fatalf("uncached read = %v, want live 999", board[0].Score)
	}

	// A real score change goes through Recompute, which busts the cache; the next
	// default read reflects the new standing (best of committed attempts: 50, 80).
	score2, acc2 := 80.0, 0.96
	res2, err := e.enroll.Reserve(ctx, comp, p1, "f2")
	if err != nil {
		t.Fatalf("reserve 2: %v", err)
	}
	if _, err := e.enroll.Commit(ctx, res2.Attempt.ID, enrollment.CommitData{Score: &score2, Accuracy: &acc2, Verdict: &verdict}); err != nil {
		t.Fatalf("commit 2: %v", err)
	}
	if err := e.svc.Recompute(ctx, comp, res.Enrollment.ID, p1, "n"); err != nil {
		t.Fatalf("recompute 2: %v", err)
	}
	if board, _ := e.svc.List(ctx, comp.ID, defaultLimit); board[0].Score != 80 {
		t.Fatalf("post-bust read = %v, want fresh 80", board[0].Score)
	}
}

func TestLeaderboardAverageQualify(t *testing.T) {
	e := setup(t)
	comp := e.comp(t, competition.ScoringAverage, 3) // need 3 to qualify
	p1 := e.player(t, "erin")

	// Only 2 committed -> not qualified -> not on board.
	e.runAttempt(t, comp, p1, "e1", 50, 0.95)
	e.runAttempt(t, comp, p1, "e2", 60, 0.95)
	board, _ := e.svc.List(context.Background(), comp.ID, 10)
	if len(board) != 0 {
		t.Fatalf("partial average should not qualify, board=%+v", board)
	}

	// Third attempt qualifies; average of 50,60,70 = 60.
	e.runAttempt(t, comp, p1, "e3", 70, 0.95)
	board, _ = e.svc.List(context.Background(), comp.ID, 10)
	if len(board) != 1 || board[0].Score != 60 {
		t.Fatalf("average qualify failed: %+v", board)
	}
}
