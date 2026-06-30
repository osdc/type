package review

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/osdc/type/internal/anticheat"
	"github.com/osdc/type/internal/audit"
	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/enrollment"
	"github.com/osdc/type/internal/id"
	"github.com/osdc/type/internal/leaderboard"
)

type env struct {
	q      *sqlc.Queries
	enroll *enrollment.Service
	board  *leaderboard.Service
	audit  *audit.Service
	svc    *Service
}

func setup(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://type:type@localhost:5432/type?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres not reachable; skipping review test")
	}
	rurl := os.Getenv("REDIS_URL")
	if rurl == "" {
		rurl = "redis://localhost:6379/0"
	}
	opt, _ := redis.ParseURL(rurl)
	rdb := redis.NewClient(opt)
	if rdb.Ping(ctx).Err() != nil {
		t.Skip("redis not reachable; skipping review test")
	}
	q := sqlc.New(pool)
	aud := audit.NewService(q)
	board := leaderboard.NewService(pool, q, rdb)
	return &env{
		q: q, enroll: enrollment.NewService(pool, q, rdb), board: board, audit: aud,
		svc: NewService(q, aud, board),
	}
}

func (e *env) comp(t *testing.T) sqlc.Competition {
	t.Helper()
	ctx := context.Background()
	gh := time.Now().UnixNano()
	org, _ := e.q.UpsertOrganizer(ctx, sqlc.UpsertOrganizerParams{ID: id.New(id.Organizer), GithubID: gh, Name: "O"})
	opens := time.Now().Add(-time.Hour)
	closes := time.Now().Add(time.Hour)
	c, err := e.q.CreateCompetition(ctx, sqlc.CreateCompetitionParams{
		ID: id.New(id.Competition), OrganizerID: org.ID, Name: "C",
		Mode: competition.ModeIndividual, AttemptsN: 5, Scoring: competition.ScoringBest,
		MinAttemptsToQualify: 1, PromptLanguage: "english-1k", PromptLengthType: "words",
		PromptLengthValue: 10, AccuracyFloor: 0.9, AbandonRefundCap: 2,
		TimingType: competition.TimingWindow, OpensAt: &opens, ClosesAt: &closes,
		JoinCode: id.JoinCode(), Status: competition.StatusOpen, Visibility: competition.VisibilityUnlisted,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *env) player(t *testing.T, name string) string {
	t.Helper()
	gh := time.Now().UnixNano() + int64(len(name)*13+1)
	p, err := e.q.UpsertPlayer(context.Background(), sqlc.UpsertPlayerParams{
		ID: id.New(id.Player), GithubID: gh, Login: fmt.Sprintf("%s%d", name, gh), DisplayName: name,
	})
	if err != nil {
		t.Fatalf("player: %v", err)
	}
	return p.ID
}

// attempt reserves, stores audit, commits with the given verdict/score, and
// recomputes. Returns the attempt id.
func (e *env) attempt(t *testing.T, comp sqlc.Competition, playerID, key string, ks []anticheat.Keystroke, score float64, verdict string) string {
	t.Helper()
	ctx := context.Background()
	res, err := e.enroll.Reserve(ctx, comp, playerID, key)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if err := e.audit.Store(ctx, res.Attempt.ID, ks, nil); err != nil {
		t.Fatalf("audit: %v", err)
	}
	acc := 0.95
	if _, err := e.enroll.Commit(ctx, res.Attempt.ID, enrollment.CommitData{Score: &score, Accuracy: &acc, Verdict: &verdict}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := e.board.Recompute(ctx, comp, res.Enrollment.ID, playerID, "n"); err != nil {
		t.Fatalf("recompute: %v", err)
	}
	return res.Attempt.ID
}

func uniformKs(n int, interval int64) []anticheat.Keystroke {
	ks := make([]anticheat.Keystroke, n)
	var tms int64
	for i := range ks {
		tms += interval
		ks[i] = anticheat.Keystroke{K: "a", T: tms}
	}
	return ks
}

func variedKs(n int, base int64) []anticheat.Keystroke {
	ks := make([]anticheat.Keystroke, n)
	jit := []int64{-40, 35, -25, 50, 10}
	var tms int64
	for i := range ks {
		d := base + jit[i%len(jit)]
		if d < 1 {
			d = 1
		}
		tms += d
		ks[i] = anticheat.Keystroke{K: "a", T: tms}
	}
	return ks
}

func TestFingerprintFlagsBot(t *testing.T) {
	e := setup(t)
	comp := e.comp(t)
	bot := e.player(t, "bot")
	// Two attempts with an identical, machine-uniform cadence.
	e.attempt(t, comp, bot, "b1", uniformKs(30, 80), 90, anticheat.VerdictFlagged)
	e.attempt(t, comp, bot, "b2", uniformKs(30, 80), 91, anticheat.VerdictFlagged)

	rep, err := e.svc.Fingerprint(context.Background(), comp.ID, bot)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Suspicious {
		t.Fatalf("bot fingerprint not suspicious: %+v", rep)
	}
}

func TestFingerprintAllowsHuman(t *testing.T) {
	e := setup(t)
	comp := e.comp(t)
	human := e.player(t, "human")
	// Two attempts with clearly different cadences.
	e.attempt(t, comp, human, "h1", variedKs(30, 90), 55, anticheat.VerdictAccepted)
	e.attempt(t, comp, human, "h2", variedKs(30, 200), 52, anticheat.VerdictAccepted)

	rep, err := e.svc.Fingerprint(context.Background(), comp.ID, human)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Suspicious {
		t.Fatalf("human fingerprint flagged as suspicious: %+v", rep)
	}
}

func TestListFlaggedReturnsHeldAttempts(t *testing.T) {
	e := setup(t)
	comp := e.comp(t)
	p := e.player(t, "flaggedtop")
	e.attempt(t, comp, p, "f1", uniformKs(20, 80), 120, anticheat.VerdictFlagged)

	flagged, err := e.svc.ListFlagged(context.Background(), comp.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(flagged) != 1 {
		t.Fatalf("expected one flagged entry, got %+v", flagged)
	}
}

func TestReviewRejectZeroesScore(t *testing.T) {
	e := setup(t)
	comp := e.comp(t)
	p := e.player(t, "review")
	aid := e.attempt(t, comp, p, "r1", variedKs(20, 90), 70, anticheat.VerdictFlagged)

	// Before review: flagged scores are held out of the public board.
	board, _ := e.board.List(context.Background(), comp.ID, 10)
	if len(board) != 0 {
		t.Fatalf("pre-review board = %+v, want empty", board)
	}

	if err := e.svc.Review(context.Background(), comp, aid, "reject"); err != nil {
		t.Fatalf("review reject: %v", err)
	}
	board, _ = e.board.List(context.Background(), comp.ID, 10)
	if len(board) != 1 || board[0].Score != 0 {
		t.Fatalf("post-reject board = %+v, want score 0", board)
	}
}

func TestReviewAndReplayRejectCrossCompetitionAttempt(t *testing.T) {
	e := setup(t)
	ownerComp := e.comp(t)
	otherComp := e.comp(t)
	p := e.player(t, "crossreview")
	aid := e.attempt(t, ownerComp, p, "x1", variedKs(20, 90), 70, anticheat.VerdictFlagged)

	if err := e.svc.Review(context.Background(), otherComp, aid, "reject"); err == nil {
		t.Fatal("cross-competition review succeeded")
	}
	if _, _, err := e.svc.Replay(context.Background(), otherComp.ID, aid); err == nil {
		t.Fatal("cross-competition replay succeeded")
	}
}
