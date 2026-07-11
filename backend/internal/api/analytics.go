package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/osdc/type/internal/analytics"
	"github.com/osdc/type/internal/auth"
)

func (d Deps) handleAttemptAnalytics(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	comp, err := d.Competitions.GetByJoinCode(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
		return
	}
	result, err := d.Analytics.Get(r.Context(), comp, player.ID, chi.URLParam(r, "attemptId"))
	if errors.Is(err, analytics.ErrNotFound) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "analytics unavailable")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
