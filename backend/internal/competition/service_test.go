package competition

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/id"
)

// newTestService dials the test database, skipping the test when it is unreachable
// (mirrors the run engine integration tests).
func newTestService(t *testing.T) (*Service, *sqlc.Queries) {
	t.Helper()
	ctx := context.Background()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://type:type@localhost:5432/type?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres not reachable; skipping competition service test")
	}
	t.Cleanup(pool.Close)
	q := sqlc.New(pool)
	return NewService(q), q
}

func newTestOrganizer(t *testing.T, q *sqlc.Queries) string {
	t.Helper()
	org, err := q.UpsertOrganizer(context.Background(), sqlc.UpsertOrganizerParams{
		ID:       id.New(id.Organizer),
		GithubID: time.Now().UnixNano(),
		Name:     "Test Organizer",
	})
	if err != nil {
		t.Fatalf("upsert organizer: %v", err)
	}
	return org.ID
}

func draftInput() Input {
	starts := time.Now().Add(time.Hour)
	dur := int64(10 * 60 * 1000)
	return Input{
		Name:         "Transition Test",
		Mode:         ModeIndividual,
		Scoring:      ScoringBest,
		PromptConfig: PromptConfig{Language: "english-1k", Length: PromptLength{Type: LengthWords, Value: 25}},
		Timing:       Timing{Type: TimingScheduled, StartsAt: &starts, DurationMs: &dur},
	}
}

// TestTransitionIdempotent verifies that re-issuing a transition that matches the
// current status (e.g. the scheduler already opened the competition) is a no-op
// rather than an INVALID_TRANSITION error, while genuine illegal moves still fail.
func TestTransitionIdempotent(t *testing.T) {
	svc, q := newTestService(t)
	ctx := context.Background()
	orgID := newTestOrganizer(t, q)

	comp, err := svc.Create(ctx, orgID, draftInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() { _ = svc.Delete(ctx, comp.ID, orgID) })

	// draft -> open (manual override, even though it is scheduled for later).
	if _, err := svc.Transition(ctx, comp.ID, orgID, StatusOpen); err != nil {
		t.Fatalf("draft->open: %v", err)
	}

	// open -> open is idempotent: no error (this is the bug that was fixed).
	if c, err := svc.Transition(ctx, comp.ID, orgID, StatusOpen); err != nil {
		t.Fatalf("open->open should be a no-op, got: %v", err)
	} else if c.Status != StatusOpen {
		t.Fatalf("open->open status = %q, want open", c.Status)
	}

	// A genuine illegal transition still fails.
	if _, err := svc.Transition(ctx, comp.ID, orgID, StatusFinalized); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("open->finalized err = %v, want ErrInvalidTransition", err)
	}
}
