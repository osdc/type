// Package review provides the organizer's anti-cheat review surface: listing
// flagged runs, replaying their raw stream, the cross-attempt timing fingerprint,
// abandon-abuse detection, and accept/reject decisions that re-settle the
// leaderboard (design spec §5, §9).
package review

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/osdc/type/internal/anticheat"
	"github.com/osdc/type/internal/audit"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/leaderboard"
)

// Service implements the review workflow.
type Service struct {
	q     *sqlc.Queries
	audit *audit.Service
	board *leaderboard.Service
}

// NewService constructs the review service.
func NewService(q *sqlc.Queries, aud *audit.Service, board *leaderboard.Service) *Service {
	return &Service{q: q, audit: aud, board: board}
}

// FlaggedAttempt is one flagged run in the review queue.
type FlaggedAttempt struct {
	AttemptID      string  `json:"attemptId"`
	PlayerID       string  `json:"playerId"`
	Name           string  `json:"name"`
	WPM            float64 `json:"wpm"`
	Accuracy       float64 `json:"accuracy"`
	Score          float64 `json:"score"`
	AnticheatScore float64 `json:"anticheatScore"`
	CommittedAt    string  `json:"committedAt"`
	InTopN         bool    `json:"inTopN"` // flagged placement auto-held for review
}

// ListFlagged returns flagged runs, marking those whose player currently sits in
// the public top-N (the placement the spec auto-holds for review).
func (s *Service) ListFlagged(ctx context.Context, compID string, topN int) ([]FlaggedAttempt, error) {
	rows, err := s.q.ListFlaggedAttempts(ctx, compID)
	if err != nil {
		return nil, err
	}
	top, err := s.board.List(ctx, compID, topN)
	if err != nil {
		return nil, err
	}
	inTop := map[string]bool{}
	for _, e := range top {
		inTop[e.PlayerID] = true
	}

	out := make([]FlaggedAttempt, 0, len(rows))
	for _, r := range rows {
		committed := ""
		if r.CommittedAt != nil {
			committed = r.CommittedAt.Format("2006-01-02T15:04:05Z07:00")
		}
		out = append(out, FlaggedAttempt{
			AttemptID: r.ID, PlayerID: r.PlayerID, Name: r.DisplayName,
			WPM: deref(r.Wpm), Accuracy: deref(r.Accuracy), Score: deref(r.Score),
			AnticheatScore: deref(r.AnticheatScore), CommittedAt: committed,
			InTopN: inTop[r.PlayerID],
		})
	}
	return out, nil
}

// Replay loads the stored keystroke stream and arrivals for human inspection.
func (s *Service) Replay(ctx context.Context, compID, attemptID string) ([]anticheat.Keystroke, []audit.Arrival, error) {
	attempt, err := s.q.GetAttemptForCompetition(ctx, sqlc.GetAttemptForCompetitionParams{ID: attemptID, CompetitionID: compID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, errors.New("attempt not found")
	}
	if err != nil {
		return nil, nil, err
	}
	if attempt.State != "committed" {
		return nil, nil, errors.New("attempt is not committed")
	}
	return s.audit.Replay(ctx, attemptID)
}

// FingerprintEntry is one attempt's timing profile.
type FingerprintEntry struct {
	AttemptID string  `json:"attemptId"`
	Mean      float64 `json:"mean"`
	CV        float64 `json:"cv"`
}

// FingerprintReport summarizes cross-attempt timing similarity for a player.
type FingerprintReport struct {
	Entries       []FingerprintEntry `json:"entries"`
	MaxSimilarity float64            `json:"maxSimilarity"` // 0..1; high => bot-like cadence reuse
	MaxSignature  float64            `json:"maxSignature"`  // -1..1; ~1 => replayed per-digraph timing
	Suspicious    bool               `json:"suspicious"`
}

// SuspiciousFingerprintThreshold is the similarity above which a player's
// attempts look machine-generated (same cadence across different texts).
const SuspiciousFingerprintThreshold = 0.92

// SuspiciousSignatureThreshold is the per-digraph correlation above which a
// player's attempts on different prompts look like a replayed timing model
// rather than fresh human typing.
const SuspiciousSignatureThreshold = 0.95

// Fingerprint replays a player's committed attempts and scores how alike their
// timing distributions are. A human varies attempt to attempt; a bot's cadence
// stays suspiciously stable even though the generated text differs (§9).
func (s *Service) Fingerprint(ctx context.Context, compID, playerID string) (FingerprintReport, error) {
	enroll, err := s.q.GetEnrollmentByPlayer(ctx, sqlc.GetEnrollmentByPlayerParams{
		CompetitionID: compID, PlayerID: playerID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return FingerprintReport{}, nil
	}
	if err != nil {
		return FingerprintReport{}, err
	}
	attempts, err := s.q.ListCommittedAttempts(ctx, enroll.ID)
	if err != nil {
		return FingerprintReport{}, err
	}

	var rep FingerprintReport
	profiles := make([]anticheat.TimingProfile, 0, len(attempts))
	for _, a := range attempts {
		ks, _, err := s.audit.Replay(ctx, a.ID)
		if err != nil {
			continue // no audit (e.g. forfeited); skip
		}
		p := anticheat.Profile(ks)
		profiles = append(profiles, p)
		rep.Entries = append(rep.Entries, FingerprintEntry{AttemptID: a.ID, Mean: round2(p.Mean), CV: round2(p.CV)})
	}

	for i := 0; i < len(profiles); i++ {
		for j := i + 1; j < len(profiles); j++ {
			if sim := anticheat.FingerprintSimilarity(profiles[i], profiles[j]); sim > rep.MaxSimilarity {
				rep.MaxSimilarity = sim
			}
			if sig, overlap := anticheat.SignatureSimilarity(profiles[i], profiles[j]); overlap >= anticheat.MinSignatureOverlap && sig > rep.MaxSignature {
				rep.MaxSignature = sig
			}
		}
	}
	rep.MaxSimilarity = round2(rep.MaxSimilarity)
	rep.MaxSignature = round2(rep.MaxSignature)
	rep.Suspicious = len(profiles) >= 2 &&
		(rep.MaxSimilarity >= SuspiciousFingerprintThreshold || rep.MaxSignature >= SuspiciousSignatureThreshold)
	return rep, nil
}

// AbandonAbuse lists enrollments whose abandons exceed the refund cap (§9).
func (s *Service) AbandonAbuse(ctx context.Context, compID string) ([]sqlc.ListEnrollmentsWithExcessAbandonsRow, error) {
	return s.q.ListEnrollmentsWithExcessAbandons(ctx, compID)
}

// Review applies an organizer decision. "accept" clears the flag and keeps the
// score; "reject" voids the run (score 0). Either way the player's aggregate is
// re-settled so the leaderboard reflects the decision.
func (s *Service) Review(ctx context.Context, comp sqlc.Competition, attemptID, action string) error {
	attempt, err := s.q.GetAttemptForCompetition(ctx, sqlc.GetAttemptForCompetitionParams{ID: attemptID, CompetitionID: comp.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return errors.New("attempt not found")
	}
	if err != nil {
		return err
	}
	if attempt.State != "committed" || attempt.Verdict == nil || *attempt.Verdict != anticheat.VerdictFlagged {
		return errors.New("attempt is not flagged for review")
	}

	var verdict string
	var score float64
	switch action {
	case "accept":
		verdict = anticheat.VerdictAccepted
		score = deref(attempt.Score)
	case "reject":
		verdict = anticheat.VerdictRejected
		score = 0
	default:
		return errors.New("action must be 'accept' or 'reject'")
	}

	if _, err := s.q.ReviewAttempt(ctx, sqlc.ReviewAttemptParams{ID: attemptID, Verdict: &verdict, Score: &score, CompetitionID: comp.ID}); err != nil {
		return err
	}

	player, err := s.q.GetPlayer(ctx, attempt.PlayerID)
	if err != nil {
		return err
	}
	return s.board.Recompute(ctx, comp, attempt.EnrollmentID, attempt.PlayerID, player.DisplayName)
}

func deref(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func round2(x float64) float64 { return float64(int(x*100+0.5)) / 100 }
