package enrollment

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
	"github.com/osdc/type/internal/id"
)

type testEnv struct {
	pool *pgxpool.Pool
	rdb  *redis.Client
	q    *sqlc.Queries
	svc  *Service
}

func setup(t *testing.T) *testEnv {
	t.Helper()
	ctx := context.Background()

	dsn := config.DatabaseDSN()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres not reachable; skipping ledger integration test")
	}

	rurl := os.Getenv("REDIS_URL")
	if rurl == "" {
		rurl = "redis://localhost:6379/0"
	}
	opt, _ := redis.ParseURL(rurl)
	rdb := redis.NewClient(opt)
	if rdb.Ping(ctx).Err() != nil {
		t.Skip("redis not reachable; skipping ledger integration test")
	}

	q := sqlc.New(pool)
	return &testEnv{pool: pool, rdb: rdb, q: q, svc: NewService(pool, q, rdb)}
}

func (e *testEnv) openCompetition(t *testing.T, attempts int) (sqlc.Competition, string) {
	t.Helper()
	ctx := context.Background()
	gh := time.Now().UnixNano()

	org, err := e.q.UpsertOrganizer(ctx, sqlc.UpsertOrganizerParams{
		ID: id.New(id.Organizer), GithubID: gh, Name: "Org",
	})
	if err != nil {
		t.Fatalf("organizer: %v", err)
	}
	player, err := e.q.UpsertPlayer(ctx, sqlc.UpsertPlayerParams{
		ID: id.New(id.Player), GithubID: gh + 1, Login: fmt.Sprintf("p%d", gh+1), DisplayName: "P",
	})
	if err != nil {
		t.Fatalf("player: %v", err)
	}
	opens := time.Now().Add(-time.Hour)
	closes := time.Now().Add(time.Hour)
	comp, err := e.q.CreateCompetition(ctx, sqlc.CreateCompetitionParams{
		ID: id.New(id.Competition), OrganizerID: org.ID, Name: "C",
		Mode: competition.ModeIndividual, AttemptsN: int32(attempts),
		Scoring: competition.ScoringBest, MinAttemptsToQualify: 1,
		PromptLanguage: "english-1k", PromptLengthType: "words", PromptLengthValue: 50,
		AccuracyFloor: 0.9, AbandonRefundCap: 0,
		TimingType: competition.TimingWindow, OpensAt: &opens, ClosesAt: &closes,
		JoinCode: id.JoinCode(), Status: competition.StatusOpen, Visibility: competition.VisibilityUnlisted,
	})
	if err != nil {
		t.Fatalf("competition: %v", err)
	}
	return comp, player.ID
}

func (e *testEnv) ledger(t *testing.T, comp sqlc.Competition, playerID string) sqlc.Enrollment {
	t.Helper()
	en, err := e.q.GetEnrollmentByPlayer(context.Background(), sqlc.GetEnrollmentByPlayerParams{
		CompetitionID: comp.ID, PlayerID: playerID,
	})
	if err != nil {
		t.Fatalf("get enrollment: %v", err)
	}
	return en
}

func TestReserveCommitReleaseFlow(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	comp, playerID := e.openCompetition(t, 3)

	r1, err := e.svc.Reserve(ctx, comp, playerID, "k1")
	if err != nil {
		t.Fatalf("reserve k1: %v", err)
	}
	if r1.Idempotent {
		t.Fatal("first reserve should not be idempotent")
	}
	if en := e.ledger(t, comp, playerID); en.CreditsUsed != 1 {
		t.Fatalf("used = %d, want 1", en.CreditsUsed)
	}

	r1b, err := e.svc.Reserve(ctx, comp, playerID, "k1")
	if err != nil {
		t.Fatalf("reserve k1 replay: %v", err)
	}
	if !r1b.Idempotent || r1b.Attempt.ID != r1.Attempt.ID {
		t.Fatalf("replay not idempotent: %+v", r1b)
	}
	if en := e.ledger(t, comp, playerID); en.CreditsUsed != 1 {
		t.Fatalf("used after replay = %d, want 1", en.CreditsUsed)
	}

	r2, _ := e.svc.Reserve(ctx, comp, playerID, "k2")
	_, _ = e.svc.Reserve(ctx, comp, playerID, "k3")
	if en := e.ledger(t, comp, playerID); en.CreditsUsed != 3 {
		t.Fatalf("used = %d, want 3", en.CreditsUsed)
	}

	if _, err := e.svc.Reserve(ctx, comp, playerID, "k4"); err != ErrNoCredits {
		t.Fatalf("reserve k4 err = %v, want ErrNoCredits", err)
	}

	score := 55.0
	verdict := "accepted"
	if _, err := e.svc.Commit(ctx, r1.Attempt.ID, CommitData{Score: &score, Verdict: &verdict}); err != nil {
		t.Fatalf("commit r1: %v", err)
	}
	if en := e.ledger(t, comp, playerID); en.CreditsUsed != 3 {
		t.Fatalf("after commit used=%d, want 3", en.CreditsUsed)
	}

	if _, err := e.svc.Commit(ctx, r1.Attempt.ID, CommitData{Score: &score, Verdict: &verdict}); err != nil {
		t.Fatalf("commit r1 again: %v", err)
	}

	if err := e.svc.Release(ctx, r2.Attempt.ID, false); err != nil {
		t.Fatalf("release r2: %v", err)
	}
	a, _ := e.q.GetAttempt(ctx, r2.Attempt.ID)
	if a.State != "forfeited" {
		t.Fatalf("r2 state = %s, want forfeited", a.State)
	}
}

func TestReserveRejectedWhenClosed(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	comp, playerID := e.openCompetition(t, 3)
	comp.Status = competition.StatusClosed
	if _, err := e.svc.Reserve(ctx, comp, playerID, "x"); err != ErrCompetitionClosed {
		t.Fatalf("reserve when closed err = %v, want ErrCompetitionClosed", err)
	}
}
