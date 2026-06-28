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
		JoinCode:  c.JoinCode,
		Status:    c.Status,
		CreatedAt: c.CreatedAt,
	}
}
