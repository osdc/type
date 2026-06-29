package anticheat

import "testing"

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
