package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/osdc/type/internal/auth"
)

// ownedComp resolves a competition by URL id and verifies the caller owns it.
func (d Deps) ownedComp(w http.ResponseWriter, r *http.Request) (compID string, ok bool) {
	player := auth.MustPlayer(r.Context())
	org, err := d.Auth.OrganizerFor(r.Context(), player)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not resolve organizer")
		return "", false
	}
	comp, err := d.Competitions.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeDomainError(w, err)
		return "", false
	}
	if comp.OrganizerID != org.ID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "not the owning organizer")
		return "", false
	}
	return comp.ID, true
}

// handleListFlagged returns flagged runs for organizer review.
func (d Deps) handleListFlagged(w http.ResponseWriter, r *http.Request) {
	compID, ok := d.ownedComp(w, r)
	if !ok {
		return
	}
	flagged, err := d.Review.ListFlagged(r.Context(), compID, 10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "list flagged failed")
		return
	}
	abusers, err := d.Review.AbandonAbuse(r.Context(), compID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "abandon scan failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"flagged": flagged, "abandonAbuse": abusers})
}

// handleReplayAttempt returns the stored keystroke stream for an attempt.
func (d Deps) handleReplayAttempt(w http.ResponseWriter, r *http.Request) {
	compID, ok := d.ownedComp(w, r)
	if !ok {
		return
	}
	ks, arrivals, err := d.Review.Replay(r.Context(), compID, chi.URLParam(r, "attemptId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no audit for attempt")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keystrokes": ks, "arrivals": arrivals})
}

// handleFingerprint returns a player's cross-attempt timing fingerprint.
func (d Deps) handleFingerprint(w http.ResponseWriter, r *http.Request) {
	compID, ok := d.ownedComp(w, r)
	if !ok {
		return
	}
	report, err := d.Review.Fingerprint(r.Context(), compID, chi.URLParam(r, "playerId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "fingerprint failed")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

// handleReviewAttempt applies an accept/reject decision to a flagged run.
func (d Deps) handleReviewAttempt(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	org, err := d.Auth.OrganizerFor(r.Context(), player)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not resolve organizer")
		return
	}
	comp, err := d.Competitions.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if comp.OrganizerID != org.ID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "not the owning organizer")
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := d.Review.Review(r.Context(), comp, chi.URLParam(r, "attemptId"), body.Action); err != nil {
		writeError(w, http.StatusBadRequest, "REVIEW_FAILED", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
