// Package competition owns competition configuration, persistence, lifecycle and
// the join-code flow. Config validation here is pure and the primary unit-test
// target for this layer.
package competition

import (
	"fmt"
	"strings"
	"time"

	"github.com/codelif/type/internal/wordlists"
)

// Enumerations mirrored from the data model (§10).
const (
	ModeHeat       = "heat"
	ModeIndividual = "individual"

	ScoringBest    = "best_of_n"
	ScoringAverage = "average_of_n"

	LengthWords = "words"
	LengthTime  = "time"

	TimingScheduled = "scheduled"
	TimingWindow    = "window"

	StatusDraft     = "draft"
	StatusOpen      = "open"
	StatusClosed    = "closed"
	StatusFinalized = "finalized"

	VisibilityPublic   = "public"
	VisibilityUnlisted = "unlisted"
)

// Bounds applied during validation.
const (
	defaultAttempts      = 3
	defaultAccuracyFloor = 0.90
	defaultRefundCap     = 2
	defaultWordCount     = 50
	defaultTimeSeconds   = 30

	maxAttempts   = 50
	maxWordCount  = 500
	minTimeSecs   = 5
	maxTimeSecs   = 600
	maxRefundCap  = 100
	maxNameLength = 120
)

// PromptLength is the fixed-length spec for generated text.
type PromptLength struct {
	Type  string `json:"type"`  // "words" | "time"
	Value int    `json:"value"` // word count, or seconds for time mode
}

// PromptConfig selects the wordlist and length.
type PromptConfig struct {
	Language string       `json:"language"`
	Length   PromptLength `json:"length"`
}

// Timing carries one of the two timing variants.
type Timing struct {
	Type       string     `json:"type"`
	StartsAt   *time.Time `json:"startsAt,omitempty"`
	DurationMs *int64     `json:"durationMs,omitempty"`
	OpensAt    *time.Time `json:"opensAt,omitempty"`
	ClosesAt   *time.Time `json:"closesAt,omitempty"`
}

// Input is the organizer-supplied configuration (pre-validation). Optional knobs
// are pointers so we can distinguish "unset" (apply default) from an explicit
// value.
type Input struct {
	Name                 string       `json:"name"`
	Mode                 string       `json:"mode"`
	Attempts             int          `json:"attempts"`
	Scoring              string       `json:"scoring"`
	MinAttemptsToQualify *int         `json:"minAttemptsToQualify,omitempty"`
	PromptConfig         PromptConfig `json:"promptConfig"`
	AccuracyFloor        *float64     `json:"accuracyFloor,omitempty"`
	AbandonRefundCap     *int         `json:"abandonRefundCap,omitempty"`
	Timing               Timing       `json:"timing"`
	Visibility           string       `json:"visibility,omitempty"`
}

// Normalized is a validated configuration with all defaults applied, mapping
// directly onto the flat DB columns.
type Normalized struct {
	Name                 string
	Mode                 string
	Attempts             int
	Scoring              string
	MinAttemptsToQualify int
	Language             string
	LengthType           string
	LengthValue          int
	AccuracyFloor        float64
	AbandonRefundCap     int
	TimingType           string
	StartsAt             *time.Time
	DurationMs           *int64
	OpensAt              *time.Time
	ClosesAt             *time.Time
	Visibility           string
}

// ValidationError aggregates field-level problems.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for f, m := range e.Fields {
		parts = append(parts, f+": "+m)
	}
	return "invalid config: " + strings.Join(parts, "; ")
}

// Validate checks and normalizes an Input, applying defaults. It returns a
// *ValidationError when any field is invalid.
func Validate(in Input) (Normalized, error) {
	errs := map[string]string{}
	var n Normalized

	n.Name = strings.TrimSpace(in.Name)
	if n.Name == "" {
		errs["name"] = "required"
	} else if len(n.Name) > maxNameLength {
		errs["name"] = fmt.Sprintf("must be <= %d characters", maxNameLength)
	}

	switch in.Mode {
	case ModeHeat, ModeIndividual:
		n.Mode = in.Mode
	default:
		errs["mode"] = "must be 'heat' or 'individual'"
	}

	n.Attempts = in.Attempts
	if n.Attempts == 0 {
		n.Attempts = defaultAttempts
	}
	if n.Attempts < 1 || n.Attempts > maxAttempts {
		errs["attempts"] = fmt.Sprintf("must be between 1 and %d", maxAttempts)
	}

	switch in.Scoring {
	case ScoringBest, ScoringAverage:
		n.Scoring = in.Scoring
	default:
		errs["scoring"] = "must be 'best_of_n' or 'average_of_n'"
	}

	// minAttemptsToQualify defaults to N for average, 1 for best.
	if in.MinAttemptsToQualify != nil {
		n.MinAttemptsToQualify = *in.MinAttemptsToQualify
	} else if n.Scoring == ScoringAverage {
		n.MinAttemptsToQualify = n.Attempts
	} else {
		n.MinAttemptsToQualify = 1
	}
	if n.MinAttemptsToQualify < 1 || (n.Attempts >= 1 && n.MinAttemptsToQualify > n.Attempts) {
		errs["minAttemptsToQualify"] = "must be between 1 and attempts"
	}

	// Prompt config.
	n.Language = in.PromptConfig.Language
	if n.Language == "" {
		errs["promptConfig.language"] = "required"
	} else if !wordlists.Exists(n.Language) {
		errs["promptConfig.language"] = "unknown language"
	}

	n.LengthType = in.PromptConfig.Length.Type
	if n.LengthType == "" {
		n.LengthType = LengthWords
	}
	n.LengthValue = in.PromptConfig.Length.Value
	switch n.LengthType {
	case LengthWords:
		if n.LengthValue == 0 {
			n.LengthValue = defaultWordCount
		}
		if n.LengthValue < 1 || n.LengthValue > maxWordCount {
			errs["promptConfig.length.value"] = fmt.Sprintf("word count must be between 1 and %d", maxWordCount)
		}
	case LengthTime:
		if n.LengthValue == 0 {
			n.LengthValue = defaultTimeSeconds
		}
		if n.LengthValue < minTimeSecs || n.LengthValue > maxTimeSecs {
			errs["promptConfig.length.value"] = fmt.Sprintf("seconds must be between %d and %d", minTimeSecs, maxTimeSecs)
		}
	default:
		errs["promptConfig.length.type"] = "must be 'words' or 'time'"
	}

	// Accuracy floor.
	if in.AccuracyFloor != nil {
		n.AccuracyFloor = *in.AccuracyFloor
	} else {
		n.AccuracyFloor = defaultAccuracyFloor
	}
	if n.AccuracyFloor < 0 || n.AccuracyFloor > 1 {
		errs["accuracyFloor"] = "must be between 0 and 1"
	}

	// Abandon refund cap.
	if in.AbandonRefundCap != nil {
		n.AbandonRefundCap = *in.AbandonRefundCap
	} else {
		n.AbandonRefundCap = defaultRefundCap
	}
	if n.AbandonRefundCap < 0 || n.AbandonRefundCap > maxRefundCap {
		errs["abandonRefundCap"] = fmt.Sprintf("must be between 0 and %d", maxRefundCap)
	}

	// Timing.
	switch in.Timing.Type {
	case TimingScheduled:
		n.TimingType = TimingScheduled
		if in.Timing.StartsAt == nil {
			errs["timing.startsAt"] = "required for scheduled timing"
		} else {
			n.StartsAt = in.Timing.StartsAt
		}
		if in.Timing.DurationMs == nil || *in.Timing.DurationMs <= 0 {
			errs["timing.durationMs"] = "must be > 0 for scheduled timing"
		} else {
			n.DurationMs = in.Timing.DurationMs
		}
	case TimingWindow:
		n.TimingType = TimingWindow
		if in.Timing.OpensAt == nil {
			errs["timing.opensAt"] = "required for window timing"
		}
		if in.Timing.ClosesAt == nil {
			errs["timing.closesAt"] = "required for window timing"
		}
		if in.Timing.OpensAt != nil && in.Timing.ClosesAt != nil {
			if !in.Timing.OpensAt.Before(*in.Timing.ClosesAt) {
				errs["timing.closesAt"] = "must be after opensAt"
			}
			n.OpensAt = in.Timing.OpensAt
			n.ClosesAt = in.Timing.ClosesAt
		}
	default:
		errs["timing.type"] = "must be 'scheduled' or 'window'"
	}

	// Visibility defaults to unlisted (join-code only).
	switch in.Visibility {
	case "":
		n.Visibility = VisibilityUnlisted
	case VisibilityPublic, VisibilityUnlisted:
		n.Visibility = in.Visibility
	default:
		errs["visibility"] = "must be 'public' or 'unlisted'"
	}

	if len(errs) > 0 {
		return Normalized{}, &ValidationError{Fields: errs}
	}
	return n, nil
}
