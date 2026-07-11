// Package run holds the per-run engine shared by both modes: the wire protocol,
// the run session state machine, and grading. Grading composes the deterministic
// gate, the arrival envelope result, the behavioral scorers, and net-WPM scoring
// into a single verdict (design spec §5, §8, §9).
package run

import (
	"github.com/osdc/type/internal/anticheat"
	"github.com/osdc/type/internal/scoring"
)

// GradeOutput is the full graded result of a run.
type GradeOutput struct {
	WPM            float64
	Accuracy       float64
	Score          float64
	Verdict        string // accepted | flagged | rejected
	AnticheatScore float64
	Correct        int
	Incorrect      int
	DurationMs     int64
	Reasons        []string
}

// GradeRun grades a completed run. envelopeOK reports whether every received
// batch satisfied the arrival envelope (checked during streaming). A rejected
// run still scores 0 but is graded so the credit can be burned.
//
// fixedDurationMs is > 0 for time-mode runs: the clock, not the prompt, ends the
// run, so the run is graded over exactly that window. Keystrokes that land after
// the window are dropped (the server owns the clock) and WPM is computed over the
// fixed duration rather than the active typing span.
func GradeRun(prompt string, ks []anticheat.Keystroke, envelopeOK bool, accuracyFloor float64, fixedDurationMs int64) GradeOutput {
	var duration int64
	if fixedDurationMs > 0 {
		ks = clampKeystrokes(ks, fixedDurationMs)
		duration = fixedDurationMs
	} else {
		duration = activeDuration(ks)
	}
	g := anticheat.Grade(prompt, ks)

	out := GradeOutput{Reasons: []string{}}
	out.Correct = g.Correct
	out.Incorrect = g.Incorrect
	out.DurationMs = duration

	// Always compute the displayed WPM/accuracy.
	sc := scoring.ScoreAttempt(scoring.AttemptResult{
		CorrectChars:   g.Correct,
		IncorrectChars: g.Incorrect,
		DurationMs:     duration,
	}, accuracyFloor)
	out.WPM = sc.WPM
	out.Accuracy = sc.Accuracy

	gate := anticheat.DeterministicGate(prompt, ks, duration)

	switch {
	case !envelopeOK:
		out.Verdict = anticheat.VerdictRejected
		out.Reasons = []string{"envelope_violation"}
		out.AnticheatScore = 1.0
		out.Score = 0
	case gate.Verdict == anticheat.VerdictRejected:
		out.Verdict = anticheat.VerdictRejected
		out.Reasons = gate.Reasons
		out.AnticheatScore = 1.0
		out.Score = 0
	default:
		b := anticheat.Behavioral(prompt, ks, duration)
		if b.Flagged {
			out.Verdict = anticheat.VerdictFlagged
			out.Reasons = b.Reasons
		} else {
			out.Verdict = anticheat.VerdictAccepted
		}
		out.AnticheatScore = b.Confidence
		out.Score = sc.Score
	}
	return out
}

// clampKeystrokes returns only the keystrokes whose timestamp falls within the
// fixed window [0, durationMs]. Used for time-mode grading so a client cannot
// gain by typing past the clock.
func clampKeystrokes(ks []anticheat.Keystroke, durationMs int64) []anticheat.Keystroke {
	out := make([]anticheat.Keystroke, 0, len(ks))
	for _, k := range ks {
		if k.T <= durationMs {
			out = append(out, k)
		}
	}
	return out
}

// activeDuration returns the span between the first and last keystroke (ms), the
// active typing window used for WPM and the duration floor.
func activeDuration(ks []anticheat.Keystroke) int64 {
	if len(ks) < 2 {
		return 0
	}
	minT, maxT := ks[0].T, ks[0].T
	for _, k := range ks[1:] {
		if k.T < minT {
			minT = k.T
		}
		if k.T > maxT {
			maxT = k.T
		}
	}
	return maxT - minT
}
