// Package enrollment implements the credit ledger: a player's membership in a
// competition holds N credits spent via reserve -> commit / release. Postgres is
// the authoritative ledger (atomic capacity checks); Redis mirrors it for fast
// reads. Reserve/commit are idempotent per (enrollment, idempotency key) so a
// duplicate or replayed request can't double-spend (design spec §3).
package enrollment

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/codelif/type/internal/competition"
	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/id"
	"github.com/codelif/type/internal/redisclient"
)

// Domain errors.
var (
	ErrNoCredits         = errors.New("no credits remaining")
	ErrCompetitionClosed = errors.New("competition is not open")
	ErrNotFound          = errors.New("not found")
)

// Service owns the credit ledger.
type Service struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
	rdb  *redis.Client
}

// NewService constructs the enrollment service.
func NewService(pool *pgxpool.Pool, q *sqlc.Queries, rdb *redis.Client) *Service {
	return &Service{pool: pool, q: q, rdb: rdb}
}

// Enroll creates (or returns) the caller's enrollment in a competition, seeded
// with the competition's attempt credits.
func (s *Service) Enroll(ctx context.Context, comp sqlc.Competition, playerID string) (sqlc.Enrollment, error) {
	e, err := s.q.GetOrCreateEnrollment(ctx, sqlc.GetOrCreateEnrollmentParams{
		ID:            id.New(id.Enrollment),
		CompetitionID: comp.ID,
		PlayerID:      playerID,
		CreditsTotal:  comp.AttemptsN,
	})
	if err != nil {
		return sqlc.Enrollment{}, err
	}
	s.mirror(ctx, e)
	return e, nil
}

// ReserveResult is returned by Reserve.
type ReserveResult struct {
	Attempt    sqlc.Attempt
	Enrollment sqlc.Enrollment
	Idempotent bool // true if this returned an already-reserved attempt
}

// Reserve consumes capacity for a new run. It is idempotent on idempotencyKey:
// a replay returns the existing attempt without spending another credit.
func (s *Service) Reserve(ctx context.Context, comp sqlc.Competition, playerID, idempotencyKey string) (ReserveResult, error) {
	if comp.Status != competition.StatusOpen {
		return ReserveResult{}, ErrCompetitionClosed
	}

	enroll, err := s.Enroll(ctx, comp, playerID)
	if err != nil {
		return ReserveResult{}, err
	}

	// Fast path: existing attempt for this idempotency key.
	if existing, err := s.q.GetAttemptByIdempotency(ctx, sqlc.GetAttemptByIdempotencyParams{
		EnrollmentID: enroll.ID, IdempotencyKey: &idempotencyKey,
	}); err == nil {
		return ReserveResult{Attempt: existing, Enrollment: enroll, Idempotent: true}, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return ReserveResult{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ReserveResult{}, err
	}
	defer tx.Rollback(ctx)
	qtx := s.q.WithTx(tx)

	key := idempotencyKey
	attempt, err := qtx.InsertReservedAttempt(ctx, sqlc.InsertReservedAttemptParams{
		ID:             id.New(id.Attempt),
		EnrollmentID:   enroll.ID,
		CompetitionID:  comp.ID,
		PlayerID:       playerID,
		IdempotencyKey: &key,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Concurrent insert won the race; return the existing attempt.
		existing, gerr := s.q.GetAttemptByIdempotency(ctx, sqlc.GetAttemptByIdempotencyParams{
			EnrollmentID: enroll.ID, IdempotencyKey: &key,
		})
		if gerr != nil {
			return ReserveResult{}, gerr
		}
		return ReserveResult{Attempt: existing, Enrollment: enroll, Idempotent: true}, nil
	}
	if err != nil {
		return ReserveResult{}, err
	}

	updated, err := qtx.ReserveCredit(ctx, enroll.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReserveResult{}, ErrNoCredits // at capacity; tx rollback undoes the attempt
	}
	if err != nil {
		return ReserveResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return ReserveResult{}, err
	}
	s.mirror(ctx, updated)
	return ReserveResult{Attempt: attempt, Enrollment: updated}, nil
}

// CommitData carries the graded outcome to persist on commit.
type CommitData struct {
	PromptID       *string
	HeatID         *string
	WPM            *float64
	Accuracy       *float64
	Score          *float64
	Verdict        *string
	AnticheatScore *float64
}

// Commit finalizes a reserved attempt with its grade and converts the reserved
// credit to used. Any verdict (including rejected) burns the credit. Idempotent:
// committing an already-committed attempt returns it unchanged.
func (s *Service) Commit(ctx context.Context, attemptID string, data CommitData) (sqlc.Attempt, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sqlc.Attempt{}, err
	}
	defer tx.Rollback(ctx)
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetAttempt(ctx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Attempt{}, ErrNotFound
	}
	if err != nil {
		return sqlc.Attempt{}, err
	}
	if current.State == "committed" {
		return current, nil // idempotent
	}
	if current.State != "reserved" {
		return sqlc.Attempt{}, ErrNotFound // forfeited; cannot commit
	}

	attempt, err := qtx.CommitAttempt(ctx, sqlc.CommitAttemptParams{
		ID:             attemptID,
		PromptID:       data.PromptID,
		HeatID:         data.HeatID,
		Wpm:            data.WPM,
		Accuracy:       data.Accuracy,
		Score:          data.Score,
		Verdict:        data.Verdict,
		AnticheatScore: data.AnticheatScore,
	})
	if err != nil {
		return sqlc.Attempt{}, err
	}

	updated, err := qtx.CommitCredit(ctx, current.EnrollmentID)
	if err != nil {
		return sqlc.Attempt{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return sqlc.Attempt{}, err
	}
	s.mirror(ctx, updated)
	return attempt, nil
}

// Release abandons a reserved attempt. The first refundCap abandons in an
// enrollment refund the credit; beyond that the attempt is forfeited (treated as
// used). Idempotent: releasing a non-reserved attempt is a no-op.
func (s *Service) Release(ctx context.Context, attemptID string, refundCap int) (refunded bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetAttempt(ctx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if current.State != "reserved" {
		return false, nil // already committed/forfeited; nothing to release
	}

	enroll, err := qtx.GetEnrollment(ctx, current.EnrollmentID)
	if err != nil {
		return false, err
	}

	var updated sqlc.Enrollment
	if int(enroll.Abandons) < refundCap {
		if err := qtx.DeleteReservedAttempt(ctx, attemptID); err != nil {
			return false, err
		}
		updated, err = qtx.RefundCredit(ctx, enroll.ID)
		refunded = true
	} else {
		if _, ferr := qtx.ForfeitAttempt(ctx, attemptID); ferr != nil {
			return false, ferr
		}
		updated, err = qtx.ForfeitCredit(ctx, enroll.ID)
	}
	if err != nil {
		return false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	s.mirror(ctx, updated)
	return refunded, nil
}

// mirror writes the live credit ledger to Redis for fast reads. Best-effort and
// fire-and-forget: Postgres remains authoritative, so mirror must never block or fail
// the caller's critical path (e.g. delivering a run result). The incoming ctx is not
// used because it may be cancelled the instant the caller returns.
func (s *Service) mirror(_ context.Context, e sqlc.Enrollment) {
	if s.rdb == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := s.rdb.HSet(ctx, redisclient.EnrollKey(e.CompetitionID, e.PlayerID), map[string]any{
			"total":    e.CreditsTotal,
			"used":     e.CreditsUsed,
			"reserved": e.CreditsReserved,
			"abandons": e.Abandons,
		}).Err(); err != nil {
			log.Printf("enrollment: mirror %s/%s: %v", e.CompetitionID, e.PlayerID, err)
		}
	}()
}
