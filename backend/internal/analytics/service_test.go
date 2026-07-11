package analytics

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osdc/type/internal/anticheat"
	"github.com/osdc/type/internal/audit"
	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/config"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/enrollment"
	"github.com/osdc/type/internal/id"
)

type testEnv struct {
	q      *sqlc.Queries
	audit  *audit.Service
	enroll *enrollment.Service
	svc    *Service
}

func setup(t *testing.T) *testEnv {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, config.DatabaseDSN())
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres not reachable")
	}
	q := sqlc.New(pool)
	auditSvc := audit.NewService(q)
	return &testEnv{q: q, audit: auditSvc, enroll: enrollment.NewService(pool, q, nil), svc: NewService(q, auditSvc)}
}

func (e *testEnv) competition(t *testing.T) sqlc.Competition {
	t.Helper()
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	organizer, err := e.q.UpsertOrganizer(ctx, sqlc.UpsertOrganizerParams{
		ID: id.New(id.Organizer), GithubID: stamp, Name: "Organizer",
	})
	if err != nil {
		t.Fatal(err)
	}
	opens := time.Now().Add(-time.Hour)
	closes := time.Now().Add(time.Hour)
	comp, err := e.q.CreateCompetition(ctx, sqlc.CreateCompetitionParams{
		ID: id.New(id.Competition), OrganizerID: organizer.ID, Name: "Analytics",
		Mode: competition.ModeIndividual, AttemptsN: 3, Scoring: competition.ScoringBest,
		MinAttemptsToQualify: 1, PromptLanguage: "english-1k", PromptLengthType: "words",
		PromptLengthValue: 10, AccuracyFloor: 0.9, TimingType: competition.TimingWindow,
		OpensAt: &opens, ClosesAt: &closes, JoinCode: id.JoinCode(), Status: competition.StatusOpen,
		Visibility: competition.VisibilityUnlisted,
	})
	if err != nil {
		t.Fatal(err)
	}
	return comp
}

func (e *testEnv) player(t *testing.T, suffix string) string {
	t.Helper()
	stamp := time.Now().UnixNano()
	player, err := e.q.UpsertPlayer(context.Background(), sqlc.UpsertPlayerParams{
		ID: id.New(id.Player), GithubID: stamp, Login: fmt.Sprintf("%s-%d", suffix, stamp), DisplayName: suffix,
	})
	if err != nil {
		t.Fatal(err)
	}
	return player.ID
}

func (e *testEnv) committedAttempt(t *testing.T, comp sqlc.Competition, playerID string, storeAudit bool) string {
	t.Helper()
	ctx := context.Background()
	reserved, err := e.enroll.Reserve(ctx, comp, playerID, id.New(id.Attempt))
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := e.q.CreatePrompt(ctx, sqlc.CreatePromptParams{
		ID: id.New(id.Prompt), Text: "hello", Language: "english-1k", WordCount: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	ks := []anticheat.Keystroke{{K: "h", T: 0}, {K: "e", T: 100}, {K: "l", T: 200}, {K: "l", T: 300}, {K: "o", T: 400}}
	if storeAudit {
		if err := e.audit.Store(ctx, reserved.Attempt.ID, ks, []audit.Arrival{{Seq: 0, ClientMaxT: 400, ServerElapsedMs: 400, OK: true}}); err != nil {
			t.Fatal(err)
		}
	}
	wpm, accuracy, score, verdict, anticheatScore := 20.0, 1.0, 20.0, "accepted", 0.0
	if _, err := e.enroll.Commit(ctx, reserved.Attempt.ID, enrollment.CommitData{
		PromptID: &prompt.ID, WPM: &wpm, Accuracy: &accuracy, Score: &score, Verdict: &verdict, AnticheatScore: &anticheatScore,
	}); err != nil {
		t.Fatal(err)
	}
	return reserved.Attempt.ID
}

func TestGet(t *testing.T) {
	e := setup(t)
	comp := e.competition(t)
	owner := e.player(t, "owner")
	attemptID := e.committedAttempt(t, comp, owner, true)

	result, err := e.svc.Get(context.Background(), comp, owner, attemptID)
	if err != nil {
		t.Fatal(err)
	}
	if !result.AuditAvailable || result.Prompt != "hello" || result.CorrectChars != 5 || result.IncorrectChars != 0 {
		t.Fatalf("unexpected analytics: %+v", result)
	}
	if len(result.Keystrokes) != 5 || len(result.Arrivals) != 1 {
		t.Fatalf("unexpected replay: %+v", result)
	}

	other := e.player(t, "other")
	if _, err := e.svc.Get(context.Background(), comp, other, attemptID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestGetWithoutAudit(t *testing.T) {
	e := setup(t)
	comp := e.competition(t)
	owner := e.player(t, "owner")
	attemptID := e.committedAttempt(t, comp, owner, false)

	result, err := e.svc.Get(context.Background(), comp, owner, attemptID)
	if err != nil {
		t.Fatal(err)
	}
	if result.AuditAvailable || result.WPM != 20 || result.Prompt != "hello" {
		t.Fatalf("unexpected summary: %+v", result)
	}
}

func TestPublicProfileAttemptQueries(t *testing.T) {
	e := setup(t)
	comp := e.competition(t)
	if _, err := e.q.SetCompetitionVisibility(context.Background(), sqlc.SetCompetitionVisibilityParams{
		ID: comp.ID, Visibility: competition.VisibilityPublic,
	}); err != nil {
		t.Fatal(err)
	}
	playerID := e.player(t, "owner")
	e.committedAttempt(t, comp, playerID, true)

	stats, err := e.q.GetPublicPlayerAttemptStats(context.Background(), playerID)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalRuns != 1 || stats.CompetitionsPlayed != 1 || stats.BestWpm != 20 {
		t.Fatalf("unexpected public stats: %+v", stats)
	}
	recent, err := e.q.ListRecentPublicPlayerAttempts(context.Background(), sqlc.ListRecentPublicPlayerAttemptsParams{
		PlayerID: playerID, Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 1 || recent[0].CompetitionName != "Analytics" {
		t.Fatalf("unexpected public history: %+v", recent)
	}
}
