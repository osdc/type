// Package anticheat holds the deterministic gate, the load-bearing arrival
// envelope check, the probabilistic behavioral scorers, and the cross-attempt
// timing fingerprint. Everything here is pure so it can be unit-tested and
// replayed against stored audit streams (design spec §9). Thresholds are
// deterrence + audit aids and need calibration before being trusted as an
// oracle.
//
// The behavioral layer deliberately scores the *structure* of a run rather than
// just summary statistics of the interval distribution. Summary stats (mean, CV)
// are one-dimensional and trivially reshaped by an attacker emitting keys with an
// i.i.d. random delay — tune the random range and the run sails through a CV
// threshold. The structural scorers instead exploit properties that real human
// typing has and a memoryless random-sleep loop fundamentally cannot reproduce:
// serial dependence between consecutive intervals, digraph-conditioned timing
// (the same key pair is typed at a stable speed, different pairs differ widely),
// and a right-skewed interval distribution with a long pause tail. None of these
// is a reliable flag alone — calibration against real traffic showed that slow or
// metronomic humans dip below the digraph-structure floor while still carrying
// obvious rhythm — so the structural layer flags only on their CONJUNCTION: a run
// that is at once structureless, serially independent, and unskewed. Any single
// human tell vetoes it. Defeating all three at once requires a genuine per-digraph
// keystroke-dynamics simulator, a qualitatively higher bar than a few lines of
// scripting. They flag for human review only; they never reject.
package anticheat

import (
	"math"
	"slices"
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

	// Structural scorers (see package doc). These are not independent flags: the
	// bot signature is the CONJUNCTION of all three sitting in their null zone at
	// once. Calibration on real traffic showed each one alone false-flags some
	// genuine human, so the thresholds below define per-signal "looks i.i.d." gates
	// that must ALL hold before the run is flagged. They still need ongoing
	// calibration as traffic grows.

	// Serial independence: an i.i.d. random-delay loop produces intervals with
	// ~zero lag-1 autocorrelation and a runs count indistinguishable from random.
	// Human typing has positive autocorrelation (rhythm, runs of fast keys) or
	// clustered fast/slow stretches and so deviates — that deviation vetoes a flag.
	MinSerialSamples      = 30   // need this many intervals for the stats to mean anything
	SerialAutocorrCeiling = 0.12 // |lag-1 autocorrelation| below this looks memoryless
	// |runs z-score| at or above this is strong clustering => clearly human, vetoes
	// a flag. It is NOT used as a "looks random" requirement: a genuine i.i.d. run's
	// z is ~N(0,1), so ~13% naturally exceed 1.5 — using it as a necessary condition
	// would let an eighth of real bots escape. Only the (robust) autocorrelation
	// gates "memoryless"; the runs test only adds a one-sided human veto.
	SerialRunsZCeiling = 2.5

	// Digraph structure: group intervals by the (prev,cur) key pair and compare
	// between-pair variance to within-pair variance (an ANOVA F-ratio). Skilled
	// humans type each pair at a stable speed but pairs differ widely => F >> 1. A
	// low F is necessary but NOT sufficient: slow/drifting humans also fall below
	// the floor, so the serial and shape gates must agree before flagging.
	MinDigraphGroups   = 6   // distinct repeated digraphs required before scoring
	MinDigraphOccur    = 2   // a digraph must occur at least this often to count
	DigraphFRatioFloor = 1.6 // F below this means timing barely depends on the keys

	// Distribution shape: human inter-key intervals are right-skewed (a dense fast
	// cluster with a long tail of thinking pauses). A uniform/symmetric draw has
	// ~zero skew; a clear right skew vetoes a flag.
	MinShapeSamples = 30
	ShapeSkewFloor  = 0.5
)

// Keystroke is one captured key event. K is the character, or "\b" for a
// backspace. T is monotonic milliseconds from the local "go" signal.
type Keystroke struct {
	K string `json:"k"`
	T int64  `json:"t"`
}

const SkipWordKey = "\ue000"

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

func reconstructPrompt(prompt string, ks []Keystroke) []rune {
	buf := make([]rune, 0, len(ks))
	want := []rune(prompt)
	for _, k := range ks {
		if k.K == "\b" {
			if len(buf) > 0 {
				buf = buf[:len(buf)-1]
			}
			continue
		}
		if k.K == SkipWordKey {
			if len(buf) == 0 || len(buf) >= len(want) || want[len(buf)-1] == ' ' || want[len(buf)] == ' ' {
				continue
			}
			for len(buf) < len(want) && want[len(buf)] != ' ' {
				buf = append(buf, '\ufffd')
			}
			if len(buf) < len(want) && want[len(buf)] == ' ' {
				buf = append(buf, ' ')
			}
			continue
		}
		buf = append(buf, []rune(k.K)...)
	}
	return buf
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
	typed := reconstructPrompt(prompt, ks)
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

// Behavioral runs the probabilistic scorers and flags for human review rather
// than rejecting. It composes the legacy distribution scorers (inter-key CV, the
// elite ms/char band, paste bursts) with the structural scorer (the conjunction
// of serial independence, digraph structure, and distribution shape; see package
// doc). Confidences combine with a noisy-OR so that independent signals
// agreeing — which a real human almost never does — compound toward certainty.
func Behavioral(prompt string, ks []Keystroke, durationMs int64) BehaviorScore {
	var reasons []string
	var conf float64
	flag := func(reason string, c float64) {
		reasons = append(reasons, reason)
		conf = conf + c - conf*c // noisy-OR
	}

	iv := intervals(ks)
	if len(iv) >= 3 {
		cv := coefficientOfVariation(iv)
		if cv < RoboticCVCeiling {
			// Lower CV => higher suspicion.
			flag("robotic_low_cv", 1-cv/RoboticCVCeiling)
		}
	}

	typedLen := Grade(prompt, ks).TypedLen
	if typedLen > 0 && durationMs > 0 {
		msPerChar := float64(durationMs) / float64(typedLen)
		if msPerChar >= EliteBandLow && msPerChar <= EliteBandHigh {
			flag("elite_band", 0.6)
		}
	}

	if LongestInstantBurst(ks) >= BurstMinChars {
		flag("pasted_burst", 0.7)
	}

	// Structural bot signature — a CONJUNCTION, not three independent flags. An
	// i.i.d. random-delay loop produces a run that is simultaneously (a) free of
	// digraph structure (F ≈ 1: latency doesn't depend on the key pair), (b)
	// serially independent (zero lag-1 autocorrelation and a runs count
	// indistinguishable from random), and (c) non-right-skewed (no human pause
	// tail). Calibrating against real traffic showed that each signal ALONE
	// false-flags genuine humans: slow/metronomic typists routinely dip below the F
	// floor (intra-pair drift swamps between-pair variance) while showing 0.8+
	// autocorrelation, and a thoughtful typist's pauses look like clusters. A real
	// human almost always breaks at least one of the three; the i.i.d. script trips
	// every one. So we flag ONLY when all three sit in their null zone at once —
	// any single human tell (rhythm, clustered runs, or a pause tail) vetoes the
	// flag. Requires a digraph-rich run; short/low-repetition runs skip it.
	if ratio, groups := digraphFRatio(ks); groups >= MinDigraphGroups && ratio > 0 {
		ordered := orderedIntervals(ks)
		if len(ordered) >= MinSerialSamples && len(iv) >= MinShapeSamples && stddev(ordered) > 0 {
			r1 := math.Abs(lag1Autocorr(ordered))
			rz := math.Abs(runsZScore(ordered))
			sk := skewness(iv)
			noStructure := ratio < DigraphFRatioFloor
			memoryless := r1 < SerialAutocorrCeiling   // robust serial-dependence gate
			humanClustered := rz >= SerialRunsZCeiling // one-sided human veto only
			flatShape := sk < ShapeSkewFloor
			if noStructure && memoryless && flatShape && !humanClustered {
				// Confidence deepens the further all three sit inside the null zone.
				cF := clamp01((DigraphFRatioFloor - ratio) / (DigraphFRatioFloor - 0.5))
				cS := clamp01(1 - r1/SerialAutocorrCeiling)
				cShape := clamp01((ShapeSkewFloor - sk) / (ShapeSkewFloor + 1.0))
				flag("synthetic_iid_timing", 0.6+0.35*clamp01(0.5*cF+0.25*cS+0.25*cShape))
			}
		}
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
// cross-attempt fingerprint. Sig is the per-digraph mean latency (only pairs
// seen at least MinDigraphOccur times), which captures a typist's key-pair
// "shape" independent of the text and enables cross-prompt replay detection.
type TimingProfile struct {
	Mean float64
	CV   float64
	N    int
	Sig  map[digraph]float64
}

// Profile computes a run's timing profile, including its per-digraph signature.
func Profile(ks []Keystroke) TimingProfile {
	iv := intervals(ks)
	if len(iv) == 0 {
		return TimingProfile{}
	}
	sig := make(map[digraph]float64)
	for d, vs := range digraphGaps(ks) {
		if len(vs) >= MinDigraphOccur {
			sig[d] = mean(vs)
		}
	}
	return TimingProfile{Mean: mean(iv), CV: coefficientOfVariation(iv), N: len(iv), Sig: sig}
}

// MinSignatureOverlap is the number of digraphs two profiles must share before
// their signature similarity is meaningful.
const MinSignatureOverlap = 5

// SignatureSimilarity is the Pearson correlation of two profiles' per-digraph
// latencies over the key pairs they share, in [-1,1] (it returns 0 when the
// overlap is too small). overlap is the number of shared pairs. A human re-typing
// a different text reproduces their key-pair tendencies with fresh noise (modest
// positive correlation); a synthetic per-digraph model replays them almost
// exactly across different prompts (correlation ≈ 1) — that is the replay tell.
func SignatureSimilarity(a, b TimingProfile) (sim float64, overlap int) {
	var xs, ys []float64
	for d, av := range a.Sig {
		if bv, ok := b.Sig[d]; ok {
			xs = append(xs, av)
			ys = append(ys, bv)
		}
	}
	overlap = len(xs)
	if overlap < MinSignatureOverlap {
		return 0, overlap
	}
	return round2(pearson(xs, ys)), overlap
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
	slices.Sort(ts)
	out := make([]float64, 0, len(ts)-1)
	for i := 1; i < len(ts); i++ {
		out = append(out, float64(ts[i]-ts[i-1]))
	}
	return out
}

// orderedIntervals returns inter-event gaps (ms) in recorded (typed) order —
// unlike intervals(), it does not sort, because serial-dependence analysis needs
// the original sequence. Non-positive gaps (out-of-order events) are skipped.
func orderedIntervals(ks []Keystroke) []float64 {
	if len(ks) < 2 {
		return nil
	}
	out := make([]float64, 0, len(ks)-1)
	for i := 1; i < len(ks); i++ {
		dt := float64(ks[i].T - ks[i-1].T)
		if dt > 0 {
			out = append(out, dt)
		}
	}
	return out
}

// digraph identifies a key pair by its two characters.
type digraph struct{ prev, cur rune }

// digraphGaps pairs each character-to-character transition with its latency, in
// typed order. Backspaces break the chain (a correction is not a digraph), and
// non-positive gaps are dropped.
func digraphGaps(ks []Keystroke) map[digraph][]float64 {
	groups := make(map[digraph][]float64)
	for i := 1; i < len(ks); i++ {
		if ks[i].K == "\b" || ks[i-1].K == "\b" {
			continue
		}
		dt := float64(ks[i].T - ks[i-1].T)
		if dt <= 0 {
			continue
		}
		groups[digraph{firstRune(ks[i-1].K), firstRune(ks[i].K)}] = append(
			groups[digraph{firstRune(ks[i-1].K), firstRune(ks[i].K)}], dt)
	}
	return groups
}

// lag1Autocorr returns the lag-1 autocorrelation of xs in [-1,1]. ~0 means each
// value is independent of its predecessor (memoryless); positive means rhythm.
func lag1Autocorr(xs []float64) float64 {
	n := len(xs)
	if n < 2 {
		return 0
	}
	m := mean(xs)
	var num, den float64
	for i := range n {
		d := xs[i] - m
		den += d * d
		if i+1 < n {
			num += d * (xs[i+1] - m)
		}
	}
	if den == 0 {
		return 0
	}
	return num / den
}

// runsZScore is the Wald–Wolfowitz runs-test z-statistic for xs about its median.
// For i.i.d. data it is ~0; human typing clusters fast/slow stretches, yielding
// fewer runs (negative z) of larger magnitude.
func runsZScore(xs []float64) float64 {
	med := median(xs)
	signs := make([]bool, 0, len(xs))
	var n1, n2 int
	for _, x := range xs {
		switch {
		case x > med:
			n1++
			signs = append(signs, true)
		case x < med:
			n2++
			signs = append(signs, false)
		}
	}
	if n1 == 0 || n2 == 0 {
		return 0
	}
	runs := 1
	for i := 1; i < len(signs); i++ {
		if signs[i] != signs[i-1] {
			runs++
		}
	}
	fn1, fn2 := float64(n1), float64(n2)
	fn := fn1 + fn2
	expected := 2*fn1*fn2/fn + 1
	variance := 2 * fn1 * fn2 * (2*fn1*fn2 - fn) / (fn * fn * (fn - 1))
	if variance <= 0 {
		return 0
	}
	return (float64(runs) - expected) / math.Sqrt(variance)
}

// digraphFRatio is an ANOVA-style F-ratio (between-pair variance / within-pair
// variance) over digraph latencies, considering only pairs that occur at least
// MinDigraphOccur times. It also returns the number of such repeated pairs. A
// ratio near 1 means latency barely depends on the keys (machine-like).
func digraphFRatio(ks []Keystroke) (ratio float64, groups int) {
	all := digraphGaps(ks)
	groupMeans := make([]float64, 0, len(all))
	groupSizes := make([]int, 0, len(all))
	var within float64
	var total []float64
	for _, vs := range all {
		if len(vs) < MinDigraphOccur {
			continue
		}
		gm := mean(vs)
		for _, v := range vs {
			within += (v - gm) * (v - gm)
			total = append(total, v)
		}
		groupMeans = append(groupMeans, gm)
		groupSizes = append(groupSizes, len(vs))
	}
	k := len(groupMeans)
	if k < 2 || len(total) <= k {
		return 0, k
	}
	grand := mean(total)
	var between float64
	for i, gm := range groupMeans {
		between += float64(groupSizes[i]) * (gm - grand) * (gm - grand)
	}
	msBetween := between / float64(k-1)
	msWithin := within / float64(len(total)-k)
	if msWithin == 0 {
		return math.Inf(1), k
	}
	return msBetween / msWithin, k
}

// skewness is the (population) third standardized moment. Human inter-key
// intervals are right-skewed (positive); uniform/symmetric draws sit near 0.
func skewness(xs []float64) float64 {
	n := len(xs)
	if n < 3 {
		return 0
	}
	m := mean(xs)
	sd := stddev(xs)
	if sd == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		d := (x - m) / sd
		s += d * d * d
	}
	return s / float64(n)
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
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

// pearson is the Pearson correlation coefficient of two equal-length series.
func pearson(xs, ys []float64) float64 {
	if len(xs) != len(ys) || len(xs) < 2 {
		return 0
	}
	mx, my := mean(xs), mean(ys)
	var sxy, sxx, syy float64
	for i := range xs {
		dx, dy := xs[i]-mx, ys[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx == 0 || syy == 0 {
		return 0
	}
	return sxy / math.Sqrt(sxx*syy)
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
