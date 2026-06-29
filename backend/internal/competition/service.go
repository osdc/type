package competition

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/id"
)

// Domain errors.
var (
	ErrNotFound          = errors.New("competition not found")
	ErrForbidden         = errors.New("not the owning organizer")
	ErrNotDraft          = errors.New("competition is not editable (not draft)")
	ErrInvalidTransition = errors.New("invalid status transition")
	ErrInvalidVisibility = errors.New("invalid visibility")
)

// Service provides competition persistence and lifecycle operations.
type Service struct {
	q *sqlc.Queries
}

// NewService constructs the competition service.
func NewService(q *sqlc.Queries) *Service {
	return &Service{q: q}
}

// Create validates the input and inserts a new draft competition owned by
// organizerID, generating a unique join code.
func (s *Service) Create(ctx context.Context, organizerID string, in Input) (sqlc.Competition, error) {
	n, err := Validate(in)
	if err != nil {
		return sqlc.Competition{}, err
	}
	return s.q.CreateCompetition(ctx, sqlc.CreateCompetitionParams{
		ID:                   id.New(id.Competition),
		OrganizerID:          organizerID,
		Name:                 n.Name,
		Mode:                 n.Mode,
		AttemptsN:            int32(n.Attempts),
		Scoring:              n.Scoring,
		MinAttemptsToQualify: int32(n.MinAttemptsToQualify),
		PromptLanguage:       n.Language,
		PromptLengthType:     n.LengthType,
		PromptLengthValue:    int32(n.LengthValue),
		AccuracyFloor:        n.AccuracyFloor,
		AbandonRefundCap:     int32(n.AbandonRefundCap),
		TimingType:           n.TimingType,
		StartsAt:             n.StartsAt,
		DurationMs:           n.DurationMs,
		OpensAt:              n.OpensAt,
		ClosesAt:             n.ClosesAt,
		JoinCode:             id.JoinCode(),
		Status:               StatusDraft,
		Visibility:           n.Visibility,
	})
}

// Get returns a competition by id.
func (s *Service) Get(ctx context.Context, compID string) (sqlc.Competition, error) {
	c, err := s.q.GetCompetition(ctx, compID)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Competition{}, ErrNotFound
	}
	return c, err
}

// GetByJoinCode returns a competition by its join code.
func (s *Service) GetByJoinCode(ctx context.Context, code string) (sqlc.Competition, error) {
	c, err := s.q.GetCompetitionByJoinCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Competition{}, ErrNotFound
	}
	return c, err
}

// ListByOrganizer returns all competitions owned by an organizer.
func (s *Service) ListByOrganizer(ctx context.Context, organizerID string) ([]sqlc.Competition, error) {
	return s.q.ListCompetitionsByOrganizer(ctx, organizerID)
}

// owned fetches a competition and verifies ownership.
func (s *Service) owned(ctx context.Context, compID, organizerID string) (sqlc.Competition, error) {
	c, err := s.Get(ctx, compID)
	if err != nil {
		return sqlc.Competition{}, err
	}
	if c.OrganizerID != organizerID {
		return sqlc.Competition{}, ErrForbidden
	}
	return c, nil
}

// UpdateConfig replaces the config of a draft competition after validation.
func (s *Service) UpdateConfig(ctx context.Context, compID, organizerID string, in Input) (sqlc.Competition, error) {
	c, err := s.owned(ctx, compID, organizerID)
	if err != nil {
		return sqlc.Competition{}, err
	}
	if c.Status != StatusDraft {
		return sqlc.Competition{}, ErrNotDraft
	}
	n, err := Validate(in)
	if err != nil {
		return sqlc.Competition{}, err
	}
	updated, err := s.q.UpdateCompetitionConfig(ctx, sqlc.UpdateCompetitionConfigParams{
		ID:                   compID,
		Name:                 n.Name,
		Mode:                 n.Mode,
		AttemptsN:            int32(n.Attempts),
		Scoring:              n.Scoring,
		MinAttemptsToQualify: int32(n.MinAttemptsToQualify),
		PromptLanguage:       n.Language,
		PromptLengthType:     n.LengthType,
		PromptLengthValue:    int32(n.LengthValue),
		AccuracyFloor:        n.AccuracyFloor,
		AbandonRefundCap:     int32(n.AbandonRefundCap),
		TimingType:           n.TimingType,
		StartsAt:             n.StartsAt,
		DurationMs:           n.DurationMs,
		OpensAt:              n.OpensAt,
		ClosesAt:             n.ClosesAt,
		Visibility:           n.Visibility,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Lost the draft race (status changed between read and update).
		return sqlc.Competition{}, ErrNotDraft
	}
	return updated, err
}

// Delete removes a draft competition.
func (s *Service) Delete(ctx context.Context, compID, organizerID string) error {
	if _, err := s.owned(ctx, compID, organizerID); err != nil {
		return err
	}
	return s.q.DeleteCompetition(ctx, compID)
}

// Transition moves a competition to a new status if the transition is allowed.
// Organizer-driven transitions: draft->open, open->closed, closed->finalized.
func (s *Service) Transition(ctx context.Context, compID, organizerID, to string) (sqlc.Competition, error) {
	c, err := s.owned(ctx, compID, organizerID)
	if err != nil {
		return sqlc.Competition{}, err
	}
	// Idempotent: the scheduler may have already advanced the status (e.g. auto-opened
	// a window competition) between the page load and the organizer's click. Treat a
	// no-op transition as success so a benign race never surfaces as an error.
	if c.Status == to {
		return c, nil
	}
	if !allowedTransition(c.Status, to) {
		return sqlc.Competition{}, ErrInvalidTransition
	}
	return s.q.UpdateCompetitionStatus(ctx, sqlc.UpdateCompetitionStatusParams{ID: compID, Status: to})
}

// SetStatus is an internal (non-authorizing) status setter used by the scheduler.
func (s *Service) SetStatus(ctx context.Context, compID, to string) error {
	_, err := s.q.UpdateCompetitionStatus(ctx, sqlc.UpdateCompetitionStatusParams{ID: compID, Status: to})
	return err
}

// SetVisibility publishes or unlists a competition. Unlike config edits, visibility
// can change at any point in the lifecycle.
func (s *Service) SetVisibility(ctx context.Context, compID, organizerID, visibility string) (sqlc.Competition, error) {
	if visibility != VisibilityPublic && visibility != VisibilityUnlisted {
		return sqlc.Competition{}, ErrInvalidVisibility
	}
	if _, err := s.owned(ctx, compID, organizerID); err != nil {
		return sqlc.Competition{}, err
	}
	return s.q.SetCompetitionVisibility(ctx, sqlc.SetCompetitionVisibilityParams{ID: compID, Visibility: visibility})
}

// AdminTransition moves a competition along its lifecycle without an ownership
// check (super-admin moderation). Still forward-only and idempotent.
func (s *Service) AdminTransition(ctx context.Context, compID, to string) (sqlc.Competition, error) {
	c, err := s.Get(ctx, compID)
	if err != nil {
		return sqlc.Competition{}, err
	}
	if c.Status == to {
		return c, nil
	}
	if !allowedTransition(c.Status, to) {
		return sqlc.Competition{}, ErrInvalidTransition
	}
	return s.q.UpdateCompetitionStatus(ctx, sqlc.UpdateCompetitionStatusParams{ID: compID, Status: to})
}

// AdminSetVisibility changes visibility without an ownership check.
func (s *Service) AdminSetVisibility(ctx context.Context, compID, visibility string) (sqlc.Competition, error) {
	if visibility != VisibilityPublic && visibility != VisibilityUnlisted {
		return sqlc.Competition{}, ErrInvalidVisibility
	}
	if _, err := s.Get(ctx, compID); err != nil {
		return sqlc.Competition{}, err
	}
	return s.q.SetCompetitionVisibility(ctx, sqlc.SetCompetitionVisibilityParams{ID: compID, Visibility: visibility})
}

// AdminDelete force-deletes a competition regardless of status or ownership.
func (s *Service) AdminDelete(ctx context.Context, compID string) error {
	if _, err := s.Get(ctx, compID); err != nil {
		return err
	}
	return s.q.AdminDeleteCompetition(ctx, compID)
}

// ListPublic returns the public discovery feed.
func (s *Service) ListPublic(ctx context.Context, limit int32) ([]sqlc.ListPublicCompetitionsRow, error) {
	return s.q.ListPublicCompetitions(ctx, limit)
}

// allowedTransition encodes the forward-only lifecycle (§6).
func allowedTransition(from, to string) bool {
	switch from {
	case StatusDraft:
		return to == StatusOpen
	case StatusOpen:
		return to == StatusClosed
	case StatusClosed:
		return to == StatusFinalized
	default:
		return false
	}
}
