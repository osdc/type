package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/codelif/type/internal/competition"
)

// decodeJSON reads a JSON request body into v, enforcing a size limit and
// rejecting unknown fields.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return false
	}
	return true
}

// writeError writes a structured JSON error.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": code, "message": message})
}

// writeDomainError maps known domain errors to HTTP responses.
func writeDomainError(w http.ResponseWriter, err error) {
	var ve *competition.ValidationError
	switch {
	case errors.As(err, &ve):
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":  "VALIDATION",
			"fields": ve.Fields,
		})
	case errors.Is(err, competition.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, competition.ErrForbidden):
		writeError(w, http.StatusForbidden, "FORBIDDEN", err.Error())
	case errors.Is(err, competition.ErrNotDraft):
		writeError(w, http.StatusConflict, "NOT_DRAFT", err.Error())
	case errors.Is(err, competition.ErrInvalidTransition):
		writeError(w, http.StatusConflict, "INVALID_TRANSITION", err.Error())
	case errors.Is(err, competition.ErrInvalidVisibility):
		writeError(w, http.StatusBadRequest, "INVALID_VISIBILITY", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "INTERNAL", "internal error")
	}
}
