package api

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/prompt"
	"github.com/osdc/type/internal/wordlists"
)

var practicePresets = map[string][]int{
	competition.LengthWords: {10, 25, 50, 100},
	competition.LengthTime:  {15, 30, 60, 120},
}

func (d Deps) handlePractice(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	language := q.Get("language")
	if language == "" {
		language = "english"
	}
	lengthType := q.Get("type")
	value, _ := strconv.Atoi(q.Get("value"))
	if !wordlists.Exists(language) || !slices.Contains(practicePresets[lengthType], value) {
		writeError(w, http.StatusBadRequest, "VALIDATION", "unsupported practice settings")
		return
	}
	g, err := prompt.Sample(language, lengthType, value)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not generate prompt")
		return
	}
	durationMs := 0
	if lengthType == competition.LengthTime {
		durationMs = value * 1000
	}
	writeJSON(w, http.StatusOK, map[string]any{"prompt": g.Text, "durationMs": durationMs})
}
