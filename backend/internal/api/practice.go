package api

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"strconv"

	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/prompt"
	"github.com/osdc/type/internal/wordlists"
)

func (d Deps) handlePractice(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	language := q.Get("language")
	if language == "" {
		language = "english"
	}
	lengthType := q.Get("type")
	value, _ := strconv.Atoi(q.Get("value"))
	if !wordlists.Exists(language) || !prompt.ValidPractice(lengthType, value) {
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

func (d Deps) handlePracticeRun(w http.ResponseWriter, r *http.Request) {
	run, err := d.Queries.GetPracticeRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "result not found")
		return
	}
	out := practiceRunJSON(run.ID, run.LengthType, run.LengthValue, run.Wpm, run.Accuracy, run.CreatedAt)
	out["verdict"] = run.Verdict
	out["player"] = map[string]string{"displayName": run.DisplayName, "username": run.Username, "avatarUrl": run.AvatarUrl}
	writeJSON(w, http.StatusOK, out)
}

func practiceRunJSON(id, lengthType string, lengthValue int32, wpm, accuracy float64, at time.Time) map[string]any {
	return map[string]any{
		"id": id, "lengthType": lengthType, "lengthValue": lengthValue,
		"wpm": wpm, "accuracy": accuracy, "createdAt": at.Format(time.RFC3339),
	}
}
