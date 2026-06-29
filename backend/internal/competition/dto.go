package competition

import (
	"time"

	"github.com/codelif/type/internal/db/sqlc"
)

// DTO is the JSON representation of a competition, reconstructing the nested
// config shape from the flat DB columns (mirrors the spec's Competition object).
type DTO struct {
	ID                   string       `json:"id"`
	OrganizerID          string       `json:"organizerId"`
	Name                 string       `json:"name"`
	Mode                 string       `json:"mode"`
	Attempts             int          `json:"attempts"`
	Scoring              string       `json:"scoring"`
	MinAttemptsToQualify int          `json:"minAttemptsToQualify"`
	PromptConfig         PromptConfig `json:"promptConfig"`
	AccuracyFloor        float64      `json:"accuracyFloor"`
	AbandonRefundCap     int          `json:"abandonRefundCap"`
	Timing               Timing       `json:"timing"`
	JoinCode             string       `json:"joinCode"`
	Status               string       `json:"status"`
	Visibility           string       `json:"visibility"`
	CreatedAt            time.Time    `json:"createdAt"`
}

// ToDTO converts a DB row to its JSON representation.
func ToDTO(c sqlc.Competition) DTO {
	return DTO{
		ID:                   c.ID,
		OrganizerID:          c.OrganizerID,
		Name:                 c.Name,
		Mode:                 c.Mode,
		Attempts:             int(c.AttemptsN),
		Scoring:              c.Scoring,
		MinAttemptsToQualify: int(c.MinAttemptsToQualify),
		PromptConfig: PromptConfig{
			Language: c.PromptLanguage,
			Length: PromptLength{
				Type:  c.PromptLengthType,
				Value: int(c.PromptLengthValue),
			},
		},
		AccuracyFloor:    c.AccuracyFloor,
		AbandonRefundCap: int(c.AbandonRefundCap),
		Timing: Timing{
			Type:       c.TimingType,
			StartsAt:   c.StartsAt,
			DurationMs: c.DurationMs,
			OpensAt:    c.OpensAt,
			ClosesAt:   c.ClosesAt,
		},
		JoinCode:   c.JoinCode,
		Status:     c.Status,
		Visibility: c.Visibility,
		CreatedAt:  c.CreatedAt,
	}
}

// FeedDTO is a public-feed entry: a competition plus discovery metadata, without
// organizer-only internals.
type FeedDTO struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Mode          string    `json:"mode"`
	Scoring       string    `json:"scoring"`
	Status        string    `json:"status"`
	JoinCode      string    `json:"joinCode"`
	OrganizerName string    `json:"organizerName"`
	PlayerCount   int       `json:"playerCount"`
	CreatedAt     time.Time `json:"createdAt"`
}

// ToFeedDTO converts a public-feed row to its JSON representation.
func ToFeedDTO(r sqlc.ListPublicCompetitionsRow) FeedDTO {
	return FeedDTO{
		ID:            r.ID,
		Name:          r.Name,
		Mode:          r.Mode,
		Scoring:       r.Scoring,
		Status:        r.Status,
		JoinCode:      r.JoinCode,
		OrganizerName: r.OrganizerName,
		PlayerCount:   int(r.PlayerCount),
		CreatedAt:     r.CreatedAt,
	}
}
