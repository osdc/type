package auth

import (
	"context"
	"net/http"

	"github.com/codelif/type/internal/db/sqlc"
)

type ctxKey int

const playerKey ctxKey = iota

// withPlayer stores the authenticated player on the request context.
func withPlayer(ctx context.Context, p sqlc.Player) context.Context {
	return context.WithValue(ctx, playerKey, p)
}

// PlayerFrom returns the authenticated player from the context, if any.
func PlayerFrom(ctx context.Context) (sqlc.Player, bool) {
	p, ok := ctx.Value(playerKey).(sqlc.Player)
	return p, ok
}

// MustPlayer returns the authenticated player or panics; only use behind
// RequireAuth middleware.
func MustPlayer(ctx context.Context) sqlc.Player {
	p, ok := PlayerFrom(ctx)
	if !ok {
		panic("auth: no player in context (missing RequireAuth?)")
	}
	return p
}

// tokenFromRequest extracts the session token from the cookie.
func tokenFromRequest(r *http.Request) string {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}
