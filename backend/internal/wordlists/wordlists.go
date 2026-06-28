// Package wordlists holds the embedded word sources used to generate prompts.
// Each list is a newline-separated file under data/, loaded once at startup into
// an immutable slice. Generation samples uniformly from these slices.
package wordlists

import (
	"bufio"
	"bytes"
	"embed"
	"fmt"
	"sort"
	"strings"
)

//go:embed data/*.txt
var files embed.FS

// registry maps a language id (the file name without extension) to its words.
var registry = map[string][]string{}

func init() {
	entries, err := files.ReadDir("data")
	if err != nil {
		panic("wordlists: cannot read embedded data: " + err.Error())
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".txt")
		b, err := files.ReadFile("data/" + e.Name())
		if err != nil {
			panic("wordlists: read " + e.Name() + ": " + err.Error())
		}
		registry[id] = parse(b)
	}
}

func parse(b []byte) []string {
	var words []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		w := strings.TrimSpace(sc.Text())
		if w != "" {
			words = append(words, w)
		}
	}
	return words
}

// Exists reports whether a language id is known.
func Exists(language string) bool {
	_, ok := registry[language]
	return ok
}

// Words returns the word slice for a language. The returned slice must not be
// mutated by callers.
func Words(language string) ([]string, error) {
	w, ok := registry[language]
	if !ok {
		return nil, fmt.Errorf("unknown language %q", language)
	}
	return w, nil
}

// Available returns the sorted list of known language ids.
func Available() []string {
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
