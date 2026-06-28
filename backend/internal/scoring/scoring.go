// Package scoring computes per-attempt net WPM and aggregates a player's
// committed attempts into a leaderboard score. All functions here are pure and
// are the primary unit-test target for the scoring rules (design spec §5).
package scoring

import "math"

// AttemptResult is the graded outcome of a single run, derived from the final
// text state after backspaces.
type AttemptResult struct {
	CorrectChars   int   // characters matching the prompt in final state
	IncorrectChars int   // uncorrected error characters in final state
	DurationMs     int64 // elapsed typing time
}

// Score holds the per-attempt metrics.
type Score struct {
	WPM      float64
	Accuracy float64
	Score    float64 // net WPM, or 0 if below the accuracy floor
}

// ScoreAttempt computes net WPM and accuracy. Net WPM counts only correct
// characters (uncorrected errors are excluded); an attempt whose accuracy is
// below accuracyFloor scores 0 to discourage reckless speed.
func ScoreAttempt(r AttemptResult, accuracyFloor float64) Score {
	typed := r.CorrectChars + r.IncorrectChars
	var accuracy float64
	if typed > 0 {
		accuracy = float64(r.CorrectChars) / float64(typed)
	}

	var wpm float64
	if r.DurationMs > 0 {
		minutes := float64(r.DurationMs) / 60000.0
		wpm = (float64(r.CorrectChars) / 5.0) / minutes
	}

	score := wpm
	if accuracy < accuracyFloor {
		score = 0
	}
	return Score{WPM: round2(wpm), Accuracy: round4(accuracy), Score: round2(score)}
}

// Scoring strategy identifiers (mirrors competition.Scoring*).
const (
	Best    = "best_of_n"
	Average = "average_of_n"
)

// Aggregate combines a player's committed attempt scores per the strategy.
//
//   - best_of_n: the maximum score; qualifies with >= minAttemptsToQualify
//     attempts (default 1).
//   - average_of_n: the mean score, but only qualifies once the player has
//     committed at least minAttemptsToQualify attempts (default N); a partial
//     set does not rank.
//
// accuracies are the per-attempt accuracies, averaged into aggAccuracy for the
// tie-break (§5). committed is len(scores).
func Aggregate(scores, accuracies []float64, strategy string, minAttemptsToQualify int) (agg, aggAccuracy float64, qualified bool) {
	committed := len(scores)
	if committed == 0 {
		return 0, 0, false
	}

	aggAccuracy = round4(mean(accuracies))

	switch strategy {
	case Average:
		qualified = committed >= minAttemptsToQualify
		agg = round2(mean(scores))
	default: // Best
		if minAttemptsToQualify < 1 {
			minAttemptsToQualify = 1
		}
		qualified = committed >= minAttemptsToQualify
		agg = round2(max(scores))
	}
	return agg, aggAccuracy, qualified
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var sum float64
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

func max(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	m := xs[0]
	for _, x := range xs[1:] {
		if x > m {
			m = x
		}
	}
	return m
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }
func round4(x float64) float64 { return math.Round(x*10000) / 10000 }
