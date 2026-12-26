package anticheat

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// paragraph is long and digraph-rich so the structural scorers have enough
// repeated key pairs to analyse.
const paragraph = "the quick brown fox jumps over the lazy dog while the curious " +
	"cat watches from the warm windowsill and the gentle rain taps against the " +
	"glass as the evening settles over the quiet little town near the river that " +
	"winds slowly through the green valley below the old stone bridge where " +
	"travelers often pause to rest their tired feet and share their stories"

// humanRealistic models human keystroke dynamics well enough to exercise the
// structural scorers: each digraph has its own stable base latency (wide spread
// between pairs), a slow drift gives consecutive intervals positive
// autocorrelation, and word-boundary thinking pauses produce a right-skewed
// distribution. Deterministic given seed.
func humanRealistic(text string, seed int64) []Keystroke {
	rng := rand.New(rand.NewSource(seed))
	runes := []rune(text)
	ks := make([]Keystroke, 0, len(runes))
	var t float64 = 150
	drift := 0.0
	var prev rune = -1
	for i, r := range runes {
		if i == 0 {
			ks = append(ks, Keystroke{K: string(r), T: int64(t)})
			prev = r
			continue
		}
		drift = 0.95*drift + 15.6*rng.NormFloat64() // slow AR(1) => autocorrelation
		dt := digraphBaseMs(prev, r) + drift + 6*rng.NormFloat64()
		if prev == ' ' { // word-boundary pause: structured + right-skew tail
			dt += 70 + rng.Float64()*140
		}
		if dt < 40 {
			dt = 40
		}
		t += dt
		ks = append(ks, Keystroke{K: string(r), T: int64(t)})
		prev = r
	}
	return ks
}

// digraphBaseMs is a stable per-pair latency over a wide range (~80..400ms),
// mimicking how real key pairs differ a lot (same-finger slow, alternating fast).
func digraphBaseMs(a, b rune) float64 {
	h := (uint32(a)*131 + uint32(b)*17 + 7) % 320
	return 80 + float64(h)
}

// scriptBot is the attack: emit each key after an i.i.d. uniform delay in
// [loMs,hiMs]. No digraph structure, no serial dependence, no skew.
func scriptBot(text string, loMs, hiMs int64, seed int64) []Keystroke {
	rng := rand.New(rand.NewSource(seed))
	runes := []rune(text)
	ks := make([]Keystroke, 0, len(runes))
	var t int64 = 100
	for i, r := range runes {
		if i > 0 {
			t += loMs + rng.Int63n(hiMs-loMs+1)
		}
		ks = append(ks, Keystroke{K: string(r), T: t})
	}
	return ks
}

func hasReason(reasons []string, want string) bool {
	for _, r := range reasons {
		if r == want {
			return true
		}
	}
	return false
}

func TestBehavioralAcceptsRealisticHuman(t *testing.T) {
	// Digraph-conditioned, autocorrelated, right-skewed typing must pass clean,
	// including all the structural scorers (the run is long and digraph-rich).
	for seed := int64(1); seed <= 5; seed++ {
		ks := humanRealistic(paragraph, seed)
		b := Behavioral(paragraph, ks, ks[len(ks)-1].T-ks[0].T)
		if b.Flagged {
			t.Fatalf("seed %d: realistic human flagged: %+v", seed, b)
		}
	}
}

func TestBehavioralFlagsScriptBot(t *testing.T) {
	// The i.i.d. random-delay attack at a speed that clears every legacy scorer
	// (CV ~0.23, ~100ms/char so not in the elite band) — it must still be caught,
	// purely by the structural scorers, via the absent digraph dependence.
	for seed := int64(1); seed <= 5; seed++ {
		ks := scriptBot(paragraph, 60, 140, seed)
		b := Behavioral(paragraph, ks, ks[len(ks)-1].T-ks[0].T)
		if !b.Flagged {
			t.Fatalf("seed %d: script bot not flagged: %+v", seed, b)
		}
		if !hasReason(b.Reasons, "synthetic_iid_timing") {
			t.Fatalf("seed %d: expected synthetic_iid_timing, got %v", seed, b.Reasons)
		}
	}
}

func TestBehavioralFlagsReportedUniformAttack(t *testing.T) {
	// The exact reported attack: sleep(random in [40,90]) between keys, ~180 WPM.
	ks := scriptBot(paragraph, 40, 90, 7)
	b := Behavioral(paragraph, ks, ks[len(ks)-1].T-ks[0].T)
	if !b.Flagged {
		t.Fatalf("reported uniform attack not flagged: %+v", b)
	}
}

func TestStructuralScorersNeedDigraphRichRun(t *testing.T) {
	// A short run lacks enough repeated digraphs, so the structural scorers must
	// not fire (the legacy scorers cover short runs).
	short := "hello there world"
	ks := scriptBot(short, 60, 140, 1)
	b := Behavioral(short, ks, ks[len(ks)-1].T-ks[0].T)
	if hasReason(b.Reasons, "synthetic_iid_timing") {
		t.Fatalf("structural scorer fired on a short run: %v", b.Reasons)
	}
}

// slowDriftingHuman models the real false-positive we found in production
// traffic: a slow, metronomic typist whose intra-pair drift swamps the
// between-pair differences (so the digraph F-ratio dips below the floor) yet
// whose strong autocorrelation marks them unmistakably human. The conjunction
// gate must NOT flag them — the serial-dependence tell vetoes the low F.
func slowDriftingHuman(text string, seed int64) []Keystroke {
	rng := rand.New(rand.NewSource(seed))
	runes := []rune(text)
	ks := make([]Keystroke, 0, len(runes))
	var t float64 = 200
	base := 180.0 // slow, ~55 wpm
	drift := 0.0
	for i, r := range runes {
		if i == 0 {
			ks = append(ks, Keystroke{K: string(r), T: int64(t)})
			continue
		}
		// Heavy, persistent AR(1) drift dominates the per-pair component, so F is
		// low while lag-1 autocorrelation stays high (the human signature).
		drift = 0.99*drift + 40*rng.NormFloat64()
		dt := base + drift + 4*rng.NormFloat64()
		if dt < 50 {
			dt = 50
		}
		t += dt
		ks = append(ks, Keystroke{K: string(r), T: int64(t)})
	}
	return ks
}

func TestBehavioralAcceptsSlowDriftingHuman(t *testing.T) {
	// Regression: the previous design flagged this profile (low digraph F-ratio)
	// even though its autocorrelation screams human. The conjunction must clear it.
	for seed := int64(1); seed <= 5; seed++ {
		ks := slowDriftingHuman(paragraph, seed)
		b := Behavioral(paragraph, ks, ks[len(ks)-1].T-ks[0].T)
		if hasReason(b.Reasons, "synthetic_iid_timing") {
			t.Fatalf("seed %d: slow drifting human flagged as synthetic: %+v", seed, b)
		}
	}
}

func TestSignatureSimilarityCatchesReplayedModel(t *testing.T) {
	// A deterministic per-digraph model produces near-identical per-pair latencies
	// across two different texts => signature correlation ~1.
	textA := paragraph
	textB := "every digraph keeps the same latency when a machine replays the model " +
		"across a totally different passage so the per pair shape barely moves at all"
	model := func(text string) []Keystroke {
		runes := []rune(text)
		ks := make([]Keystroke, 0, len(runes))
		var t int64 = 100
		var prev rune = -1
		for i, r := range runes {
			if i > 0 {
				t += int64(digraphBaseMs(prev, r)) // no per-attempt noise: pure replay
			}
			ks = append(ks, Keystroke{K: string(r), T: t})
			prev = r
		}
		return ks
	}
	sim, overlap := SignatureSimilarity(Profile(model(textA)), Profile(model(textB)))
	if overlap < MinSignatureOverlap {
		t.Fatalf("insufficient digraph overlap: %d", overlap)
	}
	if sim < 0.95 {
		t.Fatalf("replayed per-digraph model similarity = %v, want >= 0.95", sim)
	}

	// Two different humans (different seeds) reproduce their pair tendencies with
	// fresh noise => meaningfully lower correlation than a replayed model.
	ha := SignatureProfileSeeded(textA, 1)
	hb := SignatureProfileSeeded(textB, 2)
	humanSim, _ := SignatureSimilarity(ha, hb)
	if humanSim >= sim {
		t.Fatalf("human signature similarity %v not below replay %v", humanSim, sim)
	}
}

// SignatureProfileSeeded is a tiny helper for the replay test.
func SignatureProfileSeeded(text string, seed int64) TimingProfile {
	return Profile(humanRealistic(text, seed))
}

// humanLike builds a keystroke stream typing `text` around a base interval (ms)
// with realistic variance: the per-key jitter is a fraction of the base so the
// inter-key CV lands in the human range (~0.3), not robotically uniform.
func humanLike(text string, baseMs int64) []Keystroke {
	ks := make([]Keystroke, 0, len(text))
	var t int64
	// Fractional jitter pattern, applied relative to baseMs.
	frac := []float64{-0.4, 0.3, -0.25, 0.5, 0.1, -0.35, 0.45, -0.15}
	for i, r := range text {
		delta := baseMs + int64(float64(baseMs)*frac[i%len(frac)])
		if delta < 1 {
			delta = 1
		}
		t += delta
		ks = append(ks, Keystroke{K: string(r), T: t})
	}
	return ks
}

func TestReconstructAppliesBackspaces(t *testing.T) {
	ks := []Keystroke{
		{K: "h", T: 1}, {K: "e", T: 2}, {K: "x", T: 3},
		{K: "\b", T: 4}, {K: "l", T: 5}, {K: "l", T: 6}, {K: "o", T: 7},
	}
	if got := Reconstruct(ks); got != "hello" {
		t.Fatalf("Reconstruct = %q, want hello", got)
	}
}

func TestGradeCountsCorrectAndErrors(t *testing.T) {
	// prompt "hello", typed "hallo" => h,l,l,o correct (4), a wrong (1).
	ks := []Keystroke{{K: "h", T: 1}, {K: "a", T: 2}, {K: "l", T: 3}, {K: "l", T: 4}, {K: "o", T: 5}}
	g := Grade("hello", ks)
	if g.Correct != 4 || g.Incorrect != 1 {
		t.Fatalf("Grade = %+v, want correct=4 incorrect=1", g)
	}
}

func TestGradeExpandsWordSkip(t *testing.T) {
	ks := []Keystroke{{K: "h", T: 1}, {K: SkipWordKey, T: 2}, {K: "w", T: 3}}
	g := Grade("hello world", ks)
	if g.Correct != 3 || g.Incorrect != 4 || g.TypedLen != 7 {
		t.Fatalf("Grade = %+v", g)
	}
}

func TestGradeAdvancesAfterCompletedWord(t *testing.T) {
	ks := []Keystroke{{K: "h", T: 1}, {K: "i", T: 2}, {K: SkipWordKey, T: 3}, {K: "t", T: 4}}
	g := Grade("hi there", ks)
	if g.Correct != 4 || g.Incorrect != 0 || g.TypedLen != 4 {
		t.Fatalf("Grade = %+v", g)
	}
}

func TestGradeExpandsFinalWordSkip(t *testing.T) {
	ks := []Keystroke{{K: "h", T: 1}, {K: "i", T: 2}, {K: " ", T: 3}, {K: "t", T: 4}, {K: SkipWordKey, T: 5}}
	g := Grade("hi there", ks)
	if g.Correct != 4 || g.Incorrect != 4 || g.TypedLen != 8 {
		t.Fatalf("Grade = %+v", g)
	}
}

func TestGradeIgnoresSkipAtWordStart(t *testing.T) {
	ks := []Keystroke{{K: SkipWordKey, T: 1}, {K: "x", T: 2}}
	g := Grade("hello world", ks)
	if g.Correct != 0 || g.Incorrect != 1 || g.TypedLen != 1 {
		t.Fatalf("Grade = %+v", g)
	}
}

func TestGradeIgnoresSkipAfterDelimiter(t *testing.T) {
	ks := []Keystroke{{K: "h", T: 1}, {K: "i", T: 2}, {K: " ", T: 3}, {K: SkipWordKey, T: 4}, {K: "x", T: 5}}
	g := Grade("hi there", ks)
	if g.Correct != 3 || g.Incorrect != 1 || g.TypedLen != 4 {
		t.Fatalf("Grade = %+v", g)
	}
}

func TestGateAcceptsHumanRun(t *testing.T) {
	prompt := "the quick brown fox jumps over the lazy dog"
	ks := humanLike(prompt, 120) // ~120ms/key, well within human range
	dur := ks[len(ks)-1].T
	res := DeterministicGate(prompt, ks, dur)
	if res.Verdict != VerdictAccepted {
		t.Fatalf("human run rejected: %+v", res)
	}
}

func TestGateRejectsTooFast(t *testing.T) {
	prompt := "the quick brown fox"
	// 10ms/key => way over 240 WPM.
	ks := humanLike(prompt, 10)
	dur := ks[len(ks)-1].T
	res := DeterministicGate(prompt, ks, dur)
	if res.Verdict != VerdictRejected {
		t.Fatalf("too-fast run not rejected: %+v", res)
	}
}

func TestGateRejectsPreStartKey(t *testing.T) {
	prompt := "hello world"
	ks := humanLike(prompt, 120)
	ks[0].T = -5 // a key before "go"
	res := DeterministicGate(prompt, ks, 2000)
	if res.Verdict != VerdictRejected {
		t.Fatalf("pre-start key not rejected: %+v", res)
	}
	found := false
	for _, r := range res.Reasons {
		if r == "pre_start_key" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected pre_start_key reason, got %v", res.Reasons)
	}
}

func TestGateRejectsManyFastIntervals(t *testing.T) {
	prompt := "aaaaaaaaaaaaaaaaaaaa"
	// All 5ms intervals: median below floor and >30% under 15ms.
	ks := make([]Keystroke, len(prompt))
	for i := range prompt {
		ks[i] = Keystroke{K: "a", T: int64(i) * 5}
	}
	res := DeterministicGate(prompt, ks, int64(len(prompt))*5)
	if res.Verdict != VerdictRejected {
		t.Fatalf("machine-gun intervals not rejected: %+v", res)
	}
}

func TestEnvelope(t *testing.T) {
	// Fabricated all-at-once: client claims 30s elapsed but only 1s on server.
	if EnvelopeOK(Batch{ClientMaxT: 30000, ServerElapsedMs: 1000}) {
		t.Fatal("fabricated timeline passed the envelope")
	}
	// Legitimate: client slightly ahead within slack.
	if !EnvelopeOK(Batch{ClientMaxT: 1200, ServerElapsedMs: 1000}) {
		t.Fatal("legitimate batch failed the envelope")
	}
}

func TestBehavioralFlagsRoboticConsistency(t *testing.T) {
	// Perfectly uniform 100ms intervals => CV 0 => robotic flag.
	prompt := "consistency is suspicious when perfect"
	ks := make([]Keystroke, len(prompt))
	for i := range prompt {
		ks[i] = Keystroke{K: string(prompt[i]), T: int64(i) * 100}
	}
	b := Behavioral(prompt, ks, int64(len(prompt))*100)
	if !b.Flagged {
		t.Fatalf("perfectly uniform timing not flagged: %+v", b)
	}
}

func TestBehavioralAcceptsHuman(t *testing.T) {
	prompt := "the quick brown fox jumps over the lazy dog again"
	ks := humanLike(prompt, 150)
	b := Behavioral(prompt, ks, ks[len(ks)-1].T)
	if b.Flagged {
		t.Fatalf("human run flagged: %+v", b)
	}
}

func TestBehavioralFlagsLocalizedPasteBurst(t *testing.T) {
	// A human-paced run with a chunk pasted in the middle: the aggregate interval
	// stats stay human (so the deterministic gate would pass), but a contiguous
	// instant insertion betrays the paste.
	prompt := "the quick brown fox jumps over the lazy sleeping dog"
	ks := humanLike("the quick brown ", 120)
	t0 := ks[len(ks)-1].T
	// Paste 16 characters effectively instantly (1ms apart).
	for i, r := range "fox jumps over t" {
		ks = append(ks, Keystroke{K: string(r), T: t0 + int64(i+1)})
	}
	// Resume human typing for the remainder.
	t1 := ks[len(ks)-1].T
	for i, r := range "he lazy sleeping dog" {
		ks = append(ks, Keystroke{K: string(r), T: t1 + int64(i+1)*115})
	}

	if burst := LongestInstantBurst(ks); burst < BurstMinChars {
		t.Fatalf("LongestInstantBurst = %d, want >= %d", burst, BurstMinChars)
	}
	b := Behavioral(prompt, ks, ks[len(ks)-1].T)
	if !b.Flagged {
		t.Fatalf("localized paste burst not flagged: %+v", b)
	}
	found := false
	for _, r := range b.Reasons {
		if r == "pasted_burst" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected pasted_burst reason, got %v", b.Reasons)
	}
}

func TestLongestInstantBurstIgnoresHumanTyping(t *testing.T) {
	// A fast but human run (no instant insertions) must not register a burst.
	ks := humanLike("the quick brown fox jumps over the lazy dog", 70)
	if burst := LongestInstantBurst(ks); burst >= BurstMinChars {
		t.Fatalf("human typing flagged as burst: LongestInstantBurst = %d", burst)
	}
}

func TestFingerprintSimilarity(t *testing.T) {
	// Same timing distribution across two different texts => high similarity.
	a := Profile(humanLike("the quick brown fox", 120))
	b := Profile(humanLike("lazy dogs sleep here", 120))
	if sim := FingerprintSimilarity(a, b); sim < 0.8 {
		t.Fatalf("identical cadence similarity = %v, want >= 0.8", sim)
	}

	// Very different cadence => lower similarity.
	c := Profile(humanLike("the quick brown fox", 300))
	if sim := FingerprintSimilarity(a, c); sim >= 0.8 {
		t.Fatalf("different cadence similarity = %v, want < 0.8", sim)
	}
}

func TestReplayGoldenVectors(t *testing.T) {
	type replayVector struct {
		Name              string   `json:"name"`
		Prompt            string   `json:"prompt"`
		Keystrokes        []string `json:"keystrokes"`
		ExpectedBuffer    string   `json:"expectedBuffer"`
		ExpectedCorrect   int      `json:"expectedCorrect"`
		ExpectedIncorrect int      `json:"expectedIncorrect"`
	}

	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "replay_vectors.json"))
	if err != nil {
		t.Fatalf("read golden vectors: %v", err)
	}

	var vectors []replayVector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("unmarshal golden vectors: %v", err)
	}

	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			ks := make([]Keystroke, len(v.Keystrokes))
			for i, k := range v.Keystrokes {
				ks[i] = Keystroke{K: k, T: int64(i + 1)}
			}

			gotBuf := string(reconstructPrompt(v.Prompt, ks))
			if gotBuf != v.ExpectedBuffer {
				t.Fatalf("reconstructPrompt = %q, want %q", gotBuf, v.ExpectedBuffer)
			}

			g := Grade(v.Prompt, ks)
			if g.Correct != v.ExpectedCorrect || g.Incorrect != v.ExpectedIncorrect {
				t.Fatalf("Grade = {Correct:%d Incorrect:%d}, want {Correct:%d Incorrect:%d}",
					g.Correct, g.Incorrect, v.ExpectedCorrect, v.ExpectedIncorrect)
			}
		})
	}
}
