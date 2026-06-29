package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/codelif/type/internal/auth"
	"github.com/codelif/type/internal/competition"
	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/run"
)

// enrollmentView is the player's credit ledger as JSON.
type enrollmentView struct {
	CreditsTotal    int     `json:"creditsTotal"`
	CreditsUsed     int     `json:"creditsUsed"`
	CreditsReserved int     `json:"creditsReserved"`
	CreditsLeft     int     `json:"creditsLeft"`
	Abandons        int     `json:"abandons"`
	AggScore        float64 `json:"aggScore"`
	AggAccuracy     float64 `json:"aggAccuracy"`
	Qualified       bool    `json:"qualified"`
}

func toEnrollmentView(e sqlc.Enrollment) enrollmentView {
	return enrollmentView{
		CreditsTotal:    int(e.CreditsTotal),
		CreditsUsed:     int(e.CreditsUsed),
		CreditsReserved: int(e.CreditsReserved),
		CreditsLeft:     int(e.CreditsTotal - e.CreditsUsed - e.CreditsReserved),
		Abandons:        int(e.Abandons),
		AggScore:        e.AggScore,
		AggAccuracy:     e.AggAccuracy,
		Qualified:       e.Qualified,
	}
}

// handleGetCompetitionByCode returns the player view of a competition plus the
// caller's enrollment, if any.
func (d Deps) handleGetCompetitionByCode(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	comp, err := d.Competitions.GetByJoinCode(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	resp := map[string]any{"competition": competition.ToDTO(comp)}
	if en, err := d.Queries.GetEnrollmentByPlayer(r.Context(), sqlc.GetEnrollmentByPlayerParams{
		CompetitionID: comp.ID, PlayerID: player.ID,
	}); err == nil {
		resp["enrollment"] = toEnrollmentView(en)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "lookup failed")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleEnroll enrolls the caller in a competition via its join code.
func (d Deps) handleEnroll(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	comp, err := d.Competitions.GetByJoinCode(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	en, err := d.Enroll.Enroll(r.Context(), comp, player.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "enroll failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"competition": competition.ToDTO(comp),
		"enrollment":  toEnrollmentView(en),
	})
}

// handleWS upgrades the connection to the run engine for the authenticated player.
func (d Deps) handleWS(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	d.Run.ServeWS(w, r, run.Player{ID: player.ID, Name: player.DisplayName})
}

// handleMyCompetitions lists the competitions the caller has enrolled in, with the
// player's remaining credits — the "My competitions" view in the player app.
func (d Deps) handleMyCompetitions(w http.ResponseWriter, r *http.Request) {
	player := auth.MustPlayer(r.Context())
	rows, err := d.Queries.ListPlayerCompetitions(r.Context(), player.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "list failed")
		return
	}
	type myComp struct {
		Competition competition.DTO `json:"competition"`
		CreditsLeft int             `json:"creditsLeft"`
	}
	out := make([]myComp, 0, len(rows))
	for _, row := range rows {
		out = append(out, myComp{
			Competition: competition.ToDTO(row.Competition),
			CreditsLeft: int(row.CreditsTotal - row.CreditsUsed - row.CreditsReserved),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"competitions": out})
}

// handleLeaderboard returns the competition leaderboard by join code.
func (d Deps) handleLeaderboard(w http.ResponseWriter, r *http.Request) {
	comp, err := d.Competitions.GetByJoinCode(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	entries, err := d.Leaderboard.List(r.Context(), comp.ID, 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "leaderboard failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"competition": competition.ToDTO(comp),
		"entries":     entries,
	})
}
