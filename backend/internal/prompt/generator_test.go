package prompt

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/codelif/type/internal/competition"
	"github.com/codelif/type/internal/wordlists"
)

func testRand() *rand.Rand {
	return rand.New(rand.NewPCG(1, 2))
}

func TestBuildWordsLength(t *testing.T) {
	words := []string{"the", "quick", "brown", "fox"}
	g := build(words, competition.LengthWords, 50, testRand())
	if g.WordCount != 50 {
		t.Fatalf("WordCount = %d, want 50", g.WordCount)
	}
	if got := len(strings.Fields(g.Text)); got != 50 {
		t.Fatalf("text has %d words, want 50", got)
	}
	// Every word must come from the source list.
	allowed := map[string]bool{"the": true, "quick": true, "brown": true, "fox": true}
	for _, w := range strings.Fields(g.Text) {
		if !allowed[w] {
			t.Fatalf("unexpected word %q not in source list", w)
		}
	}
}

func TestBuildTimeLengthBuffer(t *testing.T) {
	words := []string{"a", "b", "c"}
	// 30s * 4 = 120 words buffer.
	g := build(words, competition.LengthTime, 30, testRand())
	if g.WordCount != 120 {
		t.Fatalf("time buffer WordCount = %d, want 120", g.WordCount)
	}
}

func TestBuildTimeLengthBounds(t *testing.T) {
	words := []string{"a", "b"}
	if g := build(words, competition.LengthTime, 1, testRand()); g.WordCount != 50 {
		t.Fatalf("tiny time buffer = %d, want floor 50", g.WordCount)
	}
	if g := build(words, competition.LengthTime, 600, testRand()); g.WordCount != 800 {
		t.Fatalf("huge time buffer = %d, want cap 800", g.WordCount)
	}
}

func TestBuildDeterministicWithSeed(t *testing.T) {
	words, err := wordlists.Words("english-1k")
	if err != nil {
		t.Fatalf("words: %v", err)
	}
	a := build(words, competition.LengthWords, 25, rand.New(rand.NewPCG(7, 7)))
	b := build(words, competition.LengthWords, 25, rand.New(rand.NewPCG(7, 7)))
	if a.Text != b.Text {
		t.Fatalf("same seed produced different text:\n%q\n%q", a.Text, b.Text)
	}
}

func TestBuildFreshPerCallDiffers(t *testing.T) {
	words, _ := wordlists.Words("english-1k")
	a := build(words, competition.LengthWords, 50, rand.New(rand.NewPCG(1, 1)))
	b := build(words, competition.LengthWords, 50, rand.New(rand.NewPCG(2, 2)))
	if a.Text == b.Text {
		t.Fatal("different seeds produced identical text (suspicious)")
	}
}
