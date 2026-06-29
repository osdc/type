package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/codelif/type/internal/auth"
	"github.com/codelif/type/internal/competition"
	"github.com/codelif/type/internal/wordlists"
)

// handleListLanguages returns the available wordlist ids for the organizer form.
func (d Deps) handleListLanguages(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"languages": wordlists.Available()})
}

// handleCreateCompetition creates a draft competition owned by the caller's
// organizer identity (created on first use).
func (d Deps) handleCreateCompetition(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	org, err := d.Auth.OrganizerFor(r.Context(), player)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not resolve organizer")
		return
	}
	var in competition.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	c, err := d.Competitions.Create(r.Context(), org.ID, in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, competition.ToDTO(c))
}

// handleListCompetitions lists competitions owned by the caller.
func (d Deps) handleListCompetitions(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	org, err := d.Auth.OrganizerFor(r.Context(), player)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not resolve organizer")
		return
	}
	comps, err := d.Competitions.ListByOrganizer(r.Context(), org.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "list failed")
		return
	}
	out := make([]competition.DTO, 0, len(comps))
	for _, c := range comps {
		out = append(out, competition.ToDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"competitions": out})
}

// handleGetCompetition returns a single owned competition (organizer view).
func (d Deps) handleGetCompetition(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	org, err := d.Auth.OrganizerFor(r.Context(), player)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not resolve organizer")
		return
	}
	c, err := d.Competitions.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if c.OrganizerID != org.ID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "not the owning organizer")
		return
	}
	writeJSON(w, http.StatusOK, competition.ToDTO(c))
}

// handleUpdateCompetition replaces the config of a draft competition.
func (d Deps) handleUpdateCompetition(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	org, err := d.Auth.OrganizerFor(r.Context(), player)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not resolve organizer")
		return
	}
	var in competition.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	c, err := d.Competitions.UpdateConfig(r.Context(), chi.URLParam(r, "id"), org.ID, in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, competition.ToDTO(c))
}

// handleDeleteCompetition deletes a draft competition.
func (d Deps) handleDeleteCompetition(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	org, err := d.Auth.OrganizerFor(r.Context(), player)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not resolve organizer")
		return
	}
	if err := d.Competitions.Delete(r.Context(), chi.URLParam(r, "id"), org.ID); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleSetVisibility publishes or unlists a competition (organizer-only).
func (d Deps) handleSetVisibility(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	org, err := d.Auth.OrganizerFor(r.Context(), player)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not resolve organizer")
		return
	}
	var body struct {
		Visibility string `json:"visibility"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	c, err := d.Competitions.SetVisibility(r.Context(), chi.URLParam(r, "id"), org.ID, body.Visibility)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, competition.ToDTO(c))
}

// requireOrganizer rejects callers who lack the organizer role or when organizer
// features are globally disabled. Must run behind RequireAuth.
func (d Deps) requireOrganizer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !d.Settings.OrganizersEnabled(r.Context()) {
			writeError(w, http.StatusForbidden, "ORGANIZERS_DISABLED", "organizer features are disabled")
			return
		}
		p := auth.MustPlayer(r.Context())
		if !p.IsOrganizer {
			writeError(w, http.StatusForbidden, "NOT_ORGANIZER", "you are not an organizer")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handlePublicFeed returns the public competition discovery feed (no auth required).
func (d Deps) handlePublicFeed(w http.ResponseWriter, r *http.Request) {
	if !d.Settings.PublicFeedEnabled(r.Context()) {
		writeJSON(w, http.StatusOK, map[string]any{"competitions": []competition.FeedDTO{}})
		return
	}
	rows, err := d.Competitions.ListPublic(r.Context(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "feed failed")
		return
	}
	out := make([]competition.FeedDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, competition.ToFeedDTO(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"competitions": out})
}

// handleTransitionCompetition moves a competition along its lifecycle.
func (d Deps) handleTransitionCompetition(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	org, err := d.Auth.OrganizerFor(r.Context(), player)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not resolve organizer")
		return
	}
	var body struct {
		To string `json:"to"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	c, err := d.Competitions.Transition(r.Context(), chi.URLParam(r, "id"), org.ID, body.To)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, competition.ToDTO(c))
}
