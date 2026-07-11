package analytics

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/osdc/type/internal/anticheat"
	"github.com/osdc/type/internal/audit"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/run"
)

var ErrNotFound = errors.New("attempt not found")

type Result struct {
	AttemptID      string                `json:"attemptId"`
	CompetitionID  string                `json:"competitionId"`
	Mode           string                `json:"mode"`
	Prompt         string                `json:"prompt"`
	WPM            float64               `json:"wpm"`
	Accuracy       float64               `json:"accuracy"`
	Score          float64               `json:"score"`
	Verdict        string                `json:"verdict"`
	Reasons        []string              `json:"reasons"`
	AnticheatScore float64               `json:"anticheatScore"`
	StartedAt      string                `json:"startedAt"`
	CommittedAt    *string               `json:"committedAt"`
	AuditAvailable bool                  `json:"auditAvailable"`
	CorrectChars   int                   `json:"correctChars"`
	IncorrectChars int                   `json:"incorrectChars"`
	TypedChars     int                   `json:"typedChars"`
	DurationMs     int64                 `json:"durationMs"`
	Keystrokes     []anticheat.Keystroke `json:"keystrokes"`
	Arrivals       []audit.Arrival       `json:"arrivals"`
}

type Service struct {
	q     *sqlc.Queries
	audit *audit.Service
}

func NewService(q *sqlc.Queries, auditSvc *audit.Service) *Service {
	return &Service{q: q, audit: auditSvc}
}

func (s *Service) Get(ctx context.Context, comp sqlc.Competition, playerID, attemptID string) (Result, error) {
	row, err := s.q.GetCommittedAttemptAnalytics(ctx, sqlc.GetCommittedAttemptAnalyticsParams{
		ID: attemptID, PlayerID: playerID, CompetitionID: comp.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, ErrNotFound
	}
	if err != nil {
		return Result{}, err
	}

	attempt := row.Attempt
	result := Result{
		AttemptID:      attempt.ID,
		CompetitionID:  attempt.CompetitionID,
		Mode:           comp.Mode,
		Prompt:         row.PromptText,
		WPM:            valueOrZero(attempt.Wpm),
		Accuracy:       valueOrZero(attempt.Accuracy),
		Score:          valueOrZero(attempt.Score),
		Verdict:        stringOrEmpty(attempt.Verdict),
		Reasons:        []string{},
		AnticheatScore: valueOrZero(attempt.AnticheatScore),
		StartedAt:      attempt.StartedAt.UTC().Format("2006-01-02T15:04:05.999999999Z"),
		Keystrokes:     []anticheat.Keystroke{},
		Arrivals:       []audit.Arrival{},
	}
	if attempt.CommittedAt != nil {
		committedAt := attempt.CommittedAt.UTC().Format("2006-01-02T15:04:05.999999999Z")
		result.CommittedAt = &committedAt
	}

	ks, arrivals, err := s.audit.Replay(ctx, attempt.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return Result{}, err
	}

	envelopeOK := true
	for _, arrival := range arrivals {
		if !arrival.OK {
			envelopeOK = false
			break
		}
	}
	grade := run.GradeRun(row.PromptText, ks, envelopeOK, comp.AccuracyFloor, run.RaceDurationMs(comp))
	result.AuditAvailable = true
	result.Reasons = grade.Reasons
	result.CorrectChars = grade.Correct
	result.IncorrectChars = grade.Incorrect
	result.TypedChars = anticheat.Grade(row.PromptText, ks).TypedLen
	result.DurationMs = grade.DurationMs
	result.Keystrokes = ks
	result.Arrivals = arrivals
	return result, nil
}

func valueOrZero(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func stringOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
