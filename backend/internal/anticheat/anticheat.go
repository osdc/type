// Package anticheat holds the deterministic gate, the load-bearing arrival
// envelope check, the probabilistic behavioral scorers, and the cross-attempt
// timing fingerprint. Everything here is pure so it can be unit-tested and
// replayed against stored audit streams (design spec §9). Thresholds are
// deterrence + audit aids and need calibration before being trusted as an
// oracle.
package anticheat

import (
	"math"
	"sort"
)

// Verdicts assigned to a run.
const (
	VerdictAccepted = "accepted"
	VerdictFlagged  = "flagged"
	VerdictRejected = "rejected"
)

// Thresholds (see §9). Exported so tests and calibration can reference them.
const (
	MsPerCharFloor        = 50.0 // < this => faster than ~240 WPM => reject
	EliteBandLow          = 50.0 // 50–65 ms/char "elite" band is flagged for review
	EliteBandHigh         = 65.0
	IntervalMedianFloorMs = 20.0 // median inter-key interval must be >= this
	SubFifteenFraction    = 0.30 // < 30% of intervals may be under 15 ms
	SubFifteenMs          = 15.0
	RoboticCVCeiling      = 0.15  // inter-key CV below this is suspiciously machine-like
	EnvelopeSlackMs       = 750.0 // clientMaxT must be <= serverElapsed + this

	// Paste/macro burst detection. A paste (or scripted insertion) drops many
	// characters into the stream with near-zero inter-key time. The deterministic
	// gate only inspects aggregate interval stats, so a localized burst inside an
	// otherwise human-paced run can pass it; these catch that burst directly.
	BurstIntervalMs = 8.0 // a gap below this is "instant" — no human types this fast
	BurstMinChars   = 12  // a contiguous instant insertion this long is paste-like
)

// Keystroke is one captured key event. K is the character, or "\b" for a
// backspace. T is monotonic milliseconds from the local "go" signal.
type Keystroke struct {
	K string `json:"k"`
	T int64  `json:"t"`
}

// Reconstruct replays keystrokes (applying backspaces) into the final text.
func Reconstruct(ks []Keystroke) string {
	buf := make([]rune, 0, len(ks))
	for _, k := range ks {
		if k.K == "\b" {
			if len(buf) > 0 {
				buf = buf[:len(buf)-1]
			}
			continue
		}
		for _, r := range k.K {
			buf = append(buf, r)
		}
	}
	return string(buf)
}

// GradeResult is the correctness breakdown of a reconstructed run.
type GradeResult struct {
	Correct   int
	Incorrect int
	TypedLen  int
}

// Grade compares the reconstructed final text to the prompt position-by-position.
// Characters beyond the prompt length count as incorrect (overtyping).
func Grade(prompt string, ks []Keystroke) GradeResult {
	typed := []rune(Reconstruct(ks))
	want := []rune(prompt)
	var correct, incorrect int
	for i, r := range typed {
		if i < len(want) && r == want[i] {
			correct++
		} else {
			incorrect++
		}
	}
	return GradeResult{Correct: correct, Incorrect: incorrect, TypedLen: len(typed)}
}

// GateResult is the outcome of the deterministic gate.
type GateResult struct {
	Verdict string   // VerdictAccepted or VerdictRejected
	Reasons []string // reject reasons, if any
}

// DeterministicGate applies the hard, non-probabilistic checks. Any failure
// rejects the run; a passing run is VerdictAccepted (it may still be flagged by
// the behavioral scorers afterwards).
func DeterministicGate(prompt string, ks []Keystroke, durationMs int64) GateResult {
	var reasons []string

	promptLen := len([]rune(prompt))
	g := Grade(prompt, ks)

	// Coverage: something must have been typed, and not absurdly more than the
	// prompt (overtyping beyond 1.5x is impossible for a legitimate fixed-text run).
	if g.TypedLen == 0 {
		reasons = append(reasons, "empty_run")
	} else if promptLen > 0 && g.TypedLen > promptLen*3/2 {
		reasons = append(reasons, "overtyped")
	}

	// No pre-start keys: all timestamps are measured from "go" and must be >= 0.
	for _, k := range ks {
		if k.T < 0 {
			reasons = append(reasons, "pre_start_key")
			break
		}
	}

	// Duration floor: at least MsPerCharFloor per typed character.
	if g.TypedLen > 0 && durationMs > 0 {
		msPerChar := float64(durationMs) / float64(g.TypedLen)
		if msPerChar < MsPerCharFloor {
			reasons = append(reasons, "too_fast")
		}
	}

	// Interval floors.
	iv := intervals(ks)
	if len(iv) > 0 {
		if median(iv) < IntervalMedianFloorMs {
			reasons = append(reasons, "median_interval_too_low")
		}
		if fractionUnder(iv, SubFifteenMs) >= SubFifteenFraction {
			reasons = append(reasons, "too_many_fast_intervals")
		}
	}

	if len(reasons) > 0 {
		return GateResult{Verdict: VerdictRejected, Reasons: reasons}
	}
	return GateResult{Verdict: VerdictAccepted}
}

// Batch carries the server-measured arrival envelope for one keystroke batch.
type Batch struct {
	ClientMaxT      int64 // max client timestamp in the batch
	ServerElapsedMs int64 // server-measured ms since the run's "go"
}

// EnvelopeOK reports whether a single batch is within the arrival envelope. This
// is the load-bearing absolute-clock anchor: a fabricated human-looking timeline
// delivered all at once exceeds it, and pacing delivery to pass forces real time
// to elapse (defeating the cheat).
func EnvelopeOK(b Batch) bool {
	return float64(b.ClientMaxT) <= float64(b.ServerElapsedMs)+EnvelopeSlackMs
}

// EnvelopeCheck reports whether every batch satisfied the envelope.
func EnvelopeCheck(batches []Batch) bool {
	for _, b := range batches {
		if !EnvelopeOK(b) {
			return false
		}
	}
	return true
}

// BehaviorScore is the probabilistic assessment that may flag (never reject) a run.
type BehaviorScore struct {
	Flagged    bool
	Confidence float64 // 0..1 suspicion; higher = more suspicious
	Reasons    []string
}

// Behavioral runs the probabilistic scorers: inter-key CV (robotic consistency),
// the elite ms/char band, and overall sustainability. It flags for human review
// rather than rejecting.
func Behavioral(prompt string, ks []Keystroke, durationMs int64) BehaviorScore {
	var reasons []string
	var conf float64

	iv := intervals(ks)
	if len(iv) >= 3 {
		cv := coefficientOfVariation(iv)
		if cv < RoboticCVCeiling {
			reasons = append(reasons, "robotic_low_cv")
			// Lower CV => higher suspicion.
			conf = math.Max(conf, 1-cv/RoboticCVCeiling)
		}
	}

	typedLen := len([]rune(Reconstruct(ks)))
	if typedLen > 0 && durationMs > 0 {
		msPerChar := float64(durationMs) / float64(typedLen)
		if msPerChar >= EliteBandLow && msPerChar <= EliteBandHigh {
			reasons = append(reasons, "elite_band")
			conf = math.Max(conf, 0.6)
		}
	}

	if LongestInstantBurst(ks) >= BurstMinChars {
		reasons = append(reasons, "pasted_burst")
		conf = math.Max(conf, 0.7)
	}

	return BehaviorScore{Flagged: len(reasons) > 0, Confidence: round2(conf), Reasons: reasons}
}

// LongestInstantBurst returns the length, in characters, of the longest run of
// consecutive character keystrokes joined by sub-BurstIntervalMs gaps — the
// signature of a paste or scripted insertion. Backspaces and any human-scale gap
// break the run. It is exported so it can be replayed against stored audit
// streams during review.
func LongestInstantBurst(ks []Keystroke) int {
	best, cur := 0, 0
	for i, k := range ks {
		if k.K == "\b" {
			cur = 0
			continue
		}
		if i > 0 && ks[i-1].K != "\b" && float64(ks[i].T-ks[i-1].T) < BurstIntervalMs {
			cur++
		} else {
			cur = 1
		}
		if cur > best {
			best = cur
		}
	}
	return best
}

// TimingProfile summarizes a run's inter-key timing distribution for the
// cross-attempt fingerprint.
type TimingProfile struct {
	Mean float64
	CV   float64
	N    int
}

// Profile computes a run's timing profile.
func Profile(ks []Keystroke) TimingProfile {
	iv := intervals(ks)
	if len(iv) == 0 {
		return TimingProfile{}
	}
	return TimingProfile{Mean: mean(iv), CV: coefficientOfVariation(iv), N: len(iv)}
}

// FingerprintSimilarity scores how alike two attempts' timing distributions are,
// on 0..1 (1 = identical). A human varies attempt to attempt; a bot replaying
// the same timing distribution scores suspiciously high even though the
// generated text differs (§9, platform-level).
func FingerprintSimilarity(a, b TimingProfile) float64 {
	if a.N == 0 || b.N == 0 {
		return 0
	}
	meanSim := closeness(a.Mean, b.Mean)
	cvSim := closeness(a.CV, b.CV)
	return round2((meanSim + cvSim) / 2)
}

// --- numeric helpers ---

// intervals returns the inter-key gaps (ms) between consecutive events, sorted
// by time.
func intervals(ks []Keystroke) []float64 {
	if len(ks) < 2 {
		return nil
	}
	ts := make([]int64, len(ks))
	for i, k := range ks {
		ts[i] = k.T
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
	out := make([]float64, 0, len(ts)-1)
	for i := 1; i < len(ts); i++ {
		out = append(out, float64(ts[i]-ts[i-1]))
	}
	return out
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	c := append([]float64(nil), xs...)
	sort.Float64s(c)
	n := len(c)
	if n%2 == 1 {
		return c[n/2]
	}
	return (c[n/2-1] + c[n/2]) / 2
}

func stddev(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	m := mean(xs)
	var s float64
	for _, x := range xs {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(xs)))
}

func coefficientOfVariation(xs []float64) float64 {
	m := mean(xs)
	if m == 0 {
		return 0
	}
	return stddev(xs) / m
}

func fractionUnder(xs []float64, threshold float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var c int
	for _, x := range xs {
		if x < threshold {
			c++
		}
	}
	return float64(c) / float64(len(xs))
}

// closeness maps the relative difference between two non-negative values to a
// 0..1 similarity (1 = equal).
func closeness(a, b float64) float64 {
	if a == 0 && b == 0 {
		return 1
	}
	denom := math.Max(a, b)
	if denom == 0 {
		return 1
	}
	return 1 - math.Abs(a-b)/denom
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }
