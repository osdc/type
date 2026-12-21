// Package prompt generates and persists the random text for each run. Generation
// is Monkeytype-style: sample words uniformly from a wordlist into a fixed-length
// string. Because every run draws from the same list at the same length, prompts
// are statistically equivalent in difficulty, so no per-prompt normalization is
// needed (design spec §4, §5).
package prompt

import (
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/osdc/type/internal/competition"
)

// Generated is the result of sampling a prompt.
type Generated struct {
	Text      string
	WordCount int
}

// wordCountFor decides how many words to sample for a given length spec. For
// "words" length it is the count directly. For "time" length we generate a
// generous buffer so even a very fast typist won't exhaust the text within the
// clock (~4 words/sec ceiling), bounded to a sane maximum.
func wordCountFor(lengthType string, value int) int {
	switch lengthType {
	case competition.LengthTime:
		n := value * 4
		if n < 50 {
			n = 50
		}
		if n > 2400 {
			n = 2400
		}
		return n
	default: // words
		return value
	}
}

var practicePresets = map[string][]int{
	competition.LengthWords: {10, 25, 50, 100},
	competition.LengthTime:  {15, 30, 60, 120},
}

// ValidPractice reports whether a length is one of the practice presets.
func ValidPractice(lengthType string, value int) bool {
	return slices.Contains(practicePresets[lengthType], value)
}

// sample draws n words uniformly (with replacement) from words using rng.
func sample(words []string, n int, rng *rand.Rand) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = words[rng.IntN(len(words))]
	}
	return out
}

// build samples a prompt from the given word source. Exposed for testing with a
// deterministic rng.
func build(words []string, lengthType string, value int, rng *rand.Rand) Generated {
	n := wordCountFor(lengthType, value)
	picked := sample(words, n, rng)
	return Generated{
		Text:      strings.Join(picked, " "),
		WordCount: n,
	}
}
