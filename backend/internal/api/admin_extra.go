package api

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/codelif/type/internal/competition"
	"github.com/codelif/type/internal/db/sqlc"
)

// handleAdminStats returns platform-wide counts for the admin dashboard.
func (d Deps) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	totalPlayers, _ := d.Queries.CountPlayers(ctx)
	bannedPlayers, _ := d.Queries.CountBannedPlayers(ctx)
	organizerPlayers, _ := d.Queries.CountOrganizerPlayers(ctx)
	recentSignups, _ := d.Queries.CountRecentSignups(ctx)
	totalAttempts, _ := d.Queries.CountAttempts(ctx)

	byStatus := map[string]int64{"draft": 0, "open": 0, "closed": 0, "finalized": 0}
	if rows, err := d.Queries.CountCompetitionsByStatus(ctx); err == nil {
		var total int64
		for _, row := range rows {
			byStatus[row.Status] = row.Count
			total += row.Count
		}
		byStatus["total"] = total
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"players": map[string]int64{
			"total":         totalPlayers,
			"banned":        bannedPlayers,
			"organizers":    organizerPlayers,
			"recentSignups": recentSignups,
		},
		"competitions": byStatus,
		"attempts":     totalAttempts,
	})
}

// adminCompetition is the admin-facing competition row with owner + counts.
type adminCompetition struct {
	competition.DTO
	OrganizerName string `json:"organizerName"`
	PlayerCount   int    `json:"playerCount"`
}

func listRowToCompetition(r sqlc.AdminListCompetitionsRow) sqlc.Competition {
	return sqlc.Competition{
		ID: r.ID, OrganizerID: r.OrganizerID, Name: r.Name, Mode: r.Mode,
		AttemptsN: r.AttemptsN, Scoring: r.Scoring, MinAttemptsToQualify: r.MinAttemptsToQualify,
		PromptLanguage: r.PromptLanguage, PromptLengthType: r.PromptLengthType, PromptLengthValue: r.PromptLengthValue,
		AccuracyFloor: r.AccuracyFloor, AbandonRefundCap: r.AbandonRefundCap, TimingType: r.TimingType,
		StartsAt: r.StartsAt, DurationMs: r.DurationMs, OpensAt: r.OpensAt, ClosesAt: r.ClosesAt,
		JoinCode: r.JoinCode, Status: r.Status, CreatedAt: r.CreatedAt, Visibility: r.Visibility,
	}
}

func ownerRowToCompetition(r sqlc.GetCompetitionWithOwnerRow) sqlc.Competition {
	return sqlc.Competition{
		ID: r.ID, OrganizerID: r.OrganizerID, Name: r.Name, Mode: r.Mode,
		AttemptsN: r.AttemptsN, Scoring: r.Scoring, MinAttemptsToQualify: r.MinAttemptsToQualify,
		PromptLanguage: r.PromptLanguage, PromptLengthType: r.PromptLengthType, PromptLengthValue: r.PromptLengthValue,
		AccuracyFloor: r.AccuracyFloor, AbandonRefundCap: r.AbandonRefundCap, TimingType: r.TimingType,
		StartsAt: r.StartsAt, DurationMs: r.DurationMs, OpensAt: r.OpensAt, ClosesAt: r.ClosesAt,
		JoinCode: r.JoinCode, Status: r.Status, CreatedAt: r.CreatedAt, Visibility: r.Visibility,
	}
}

func adminCompFromList(row sqlc.AdminListCompetitionsRow) adminCompetition {
	return adminCompetition{
		DTO:           competition.ToDTO(listRowToCompetition(row)),
		OrganizerName: row.OrganizerName,
		PlayerCount:   int(row.PlayerCount),
	}
}

// handleAdminListCompetitions lists competitions across all organizers.
func (d Deps) handleAdminListCompetitions(w http.ResponseWriter, r *http.Request) {
	var statusP, qP *string
	if s := r.URL.Query().Get("status"); s != "" {
		statusP = &s
	}
	if q := r.URL.Query().Get("q"); q != "" {
		qP = &q
	}
	rows, err := d.Queries.AdminListCompetitions(r.Context(), sqlc.AdminListCompetitionsParams{
		Status: statusP,
		Q:      qP,
		Lim:    int32(queryInt(r, "limit", 100, 500)),
		Off:    int32(queryInt(r, "offset", 0, 1<<30)),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not list competitions")
		return
	}
	out := make([]adminCompetition, 0, len(rows))
	for _, row := range rows {
		out = append(out, adminCompFromList(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"competitions": out})
}

// handleAdminGetCompetition returns one competition with owner metadata.
func (d Deps) handleAdminGetCompetition(w http.ResponseWriter, r *http.Request) {
	row, err := d.Queries.GetCompetitionWithOwner(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "competition not found")
		return
	}
	writeJSON(w, http.StatusOK, adminCompetition{
		DTO:           competition.ToDTO(ownerRowToCompetition(row)),
		OrganizerName: row.OrganizerName,
		PlayerCount:   int(row.PlayerCount),
	})
}

// handleAdminTransitionCompetition force-advances a competition's lifecycle.
func (d Deps) handleAdminTransitionCompetition(w http.ResponseWriter, r *http.Request) {
	var body struct {
		To string `json:"to"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	id := chi.URLParam(r, "id")
	c, err := d.Competitions.AdminTransition(r.Context(), id, body.To)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	d.audit(r.Context(), "competition.transition", "competition", id, body.To)
	writeJSON(w, http.StatusOK, competition.ToDTO(c))
}

// handleAdminSetVisibility force-sets a competition's visibility.
func (d Deps) handleAdminSetVisibility(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Visibility string `json:"visibility"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	id := chi.URLParam(r, "id")
	c, err := d.Competitions.AdminSetVisibility(r.Context(), id, body.Visibility)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	d.audit(r.Context(), "competition.visibility", "competition", id, body.Visibility)
	writeJSON(w, http.StatusOK, competition.ToDTO(c))
}

// handleAdminDeleteCompetition force-deletes any competition.
func (d Deps) handleAdminDeleteCompetition(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := d.Competitions.AdminDelete(r.Context(), id); err != nil {
		writeDomainError(w, err)
		return
	}
	d.audit(r.Context(), "competition.delete", "competition", id, "")
	w.WriteHeader(http.StatusNoContent)
}

// auditEntry is the JSON view of an admin audit log row.
type auditEntry struct {
	ID         string `json:"id"`
	Action     string `json:"action"`
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	Detail     string `json:"detail"`
	CreatedAt  string `json:"createdAt"`
}

// handleAdminListAudit returns the admin action log, newest first.
func (d Deps) handleAdminListAudit(w http.ResponseWriter, r *http.Request) {
	rows, err := d.Queries.ListAdminAudit(r.Context(), sqlc.ListAdminAuditParams{
		Limit:  int32(queryInt(r, "limit", 100, 500)),
		Offset: int32(queryInt(r, "offset", 0, 1<<30)),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not list audit log")
		return
	}
	out := make([]auditEntry, 0, len(rows))
	for _, row := range rows {
		out = append(out, auditEntry{
			ID:         row.ID,
			Action:     row.Action,
			TargetType: row.TargetType,
			TargetID:   row.TargetID,
			Detail:     row.Detail,
			CreatedAt:  row.CreatedAt.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}
