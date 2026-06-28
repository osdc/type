package competition

import (
	"errors"
	"testing"
	"time"
)

// validBase returns a minimal valid individual-mode, window-timed input.
func validBase() Input {
	opens := time.Now().Add(time.Hour)
	closes := opens.Add(2 * time.Hour)
	return Input{
		Name:    "Friday Sprint",
		Mode:    ModeIndividual,
		Scoring: ScoringBest,
		PromptConfig: PromptConfig{
			Language: "english-1k",
			Length:   PromptLength{Type: LengthWords, Value: 50},
		},
		Timing: Timing{Type: TimingWindow, OpensAt: &opens, ClosesAt: &closes},
	}
}

func TestValidateAppliesDefaults(t *testing.T) {
	n, err := Validate(validBase())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n.Attempts != defaultAttempts {
		t.Errorf("Attempts default = %d, want %d", n.Attempts, defaultAttempts)
	}
	if n.AccuracyFloor != defaultAccuracyFloor {
		t.Errorf("AccuracyFloor default = %v, want %v", n.AccuracyFloor, defaultAccuracyFloor)
	}
	if n.AbandonRefundCap != defaultRefundCap {
		t.Errorf("AbandonRefundCap default = %d, want %d", n.AbandonRefundCap, defaultRefundCap)
	}
	// best_of_n -> minAttemptsToQualify defaults to 1.
	if n.MinAttemptsToQualify != 1 {
		t.Errorf("MinAttemptsToQualify (best) = %d, want 1", n.MinAttemptsToQualify)
	}
}

func TestValidateAverageQualifyDefault(t *testing.T) {
	in := validBase()
	in.Scoring = ScoringAverage
	in.Attempts = 5
	n, err := Validate(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// average_of_n -> minAttemptsToQualify defaults to N.
	if n.MinAttemptsToQualify != 5 {
		t.Errorf("MinAttemptsToQualify (average) = %d, want 5", n.MinAttemptsToQualify)
	}
}

func TestValidateDefaultWordCount(t *testing.T) {
	in := validBase()
	in.PromptConfig.Length = PromptLength{} // unset -> words/50
	n, err := Validate(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n.LengthType != LengthWords || n.LengthValue != defaultWordCount {
		t.Errorf("length default = %s/%d, want words/%d", n.LengthType, n.LengthValue, defaultWordCount)
	}
}

func TestValidateScheduledTiming(t *testing.T) {
	start := time.Now().Add(time.Hour)
	dur := int64(600000)
	in := validBase()
	in.Timing = Timing{Type: TimingScheduled, StartsAt: &start, DurationMs: &dur}
	n, err := Validate(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n.TimingType != TimingScheduled || n.StartsAt == nil || n.DurationMs == nil {
		t.Errorf("scheduled timing not normalized: %+v", n)
	}
}

func fieldErr(t *testing.T, in Input, field string) {
	t.Helper()
	_, err := Validate(in)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError, got %v", err)
	}
	if _, ok := ve.Fields[field]; !ok {
		t.Fatalf("expected error on field %q, got fields %v", field, ve.Fields)
	}
}

func TestValidateRejectsBadFields(t *testing.T) {
	t.Run("missing name", func(t *testing.T) {
		in := validBase()
		in.Name = "  "
		fieldErr(t, in, "name")
	})
	t.Run("bad mode", func(t *testing.T) {
		in := validBase()
		in.Mode = "battle-royale"
		fieldErr(t, in, "mode")
	})
	t.Run("bad scoring", func(t *testing.T) {
		in := validBase()
		in.Scoring = "sum"
		fieldErr(t, in, "scoring")
	})
	t.Run("unknown language", func(t *testing.T) {
		in := validBase()
		in.PromptConfig.Language = "klingon"
		fieldErr(t, in, "promptConfig.language")
	})
	t.Run("word count too high", func(t *testing.T) {
		in := validBase()
		in.PromptConfig.Length.Value = maxWordCount + 1
		fieldErr(t, in, "promptConfig.length.value")
	})
	t.Run("accuracy floor out of range", func(t *testing.T) {
		in := validBase()
		f := 1.5
		in.AccuracyFloor = &f
		fieldErr(t, in, "accuracyFloor")
	})
	t.Run("qualify exceeds attempts", func(t *testing.T) {
		in := validBase()
		in.Attempts = 3
		q := 4
		in.MinAttemptsToQualify = &q
		fieldErr(t, in, "minAttemptsToQualify")
	})
	t.Run("scheduled missing duration", func(t *testing.T) {
		start := time.Now().Add(time.Hour)
		in := validBase()
		in.Timing = Timing{Type: TimingScheduled, StartsAt: &start}
		fieldErr(t, in, "timing.durationMs")
	})
	t.Run("window closes before opens", func(t *testing.T) {
		opens := time.Now().Add(2 * time.Hour)
		closes := time.Now().Add(time.Hour)
		in := validBase()
		in.Timing = Timing{Type: TimingWindow, OpensAt: &opens, ClosesAt: &closes}
		fieldErr(t, in, "timing.closesAt")
	})
	t.Run("bad timing type", func(t *testing.T) {
		in := validBase()
		in.Timing = Timing{Type: "whenever"}
		fieldErr(t, in, "timing.type")
	})
}

func TestAllowedTransition(t *testing.T) {
	cases := []struct {
		from, to string
		want     bool
	}{
		{StatusDraft, StatusOpen, true},
		{StatusOpen, StatusClosed, true},
		{StatusClosed, StatusFinalized, true},
		{StatusDraft, StatusClosed, false},
		{StatusOpen, StatusFinalized, false},
		{StatusFinalized, StatusOpen, false},
		{StatusClosed, StatusOpen, false},
	}
	for _, c := range cases {
		if got := allowedTransition(c.from, c.to); got != c.want {
			t.Errorf("allowedTransition(%s,%s) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}
