package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

const stateCookie = "type_oauth_state"

// githubUser is the subset of the GitHub user API we consume.
type githubUser struct {
	ID        int64  `json:"id"`
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
}

// GitHubAuth handles the OAuth2 authorization-code flow against GitHub.
type GitHubAuth struct {
	cfg         *oauth2.Config
	svc         *Service
	sessions    *Sessions
	frontendURL string
	configured  bool
	// loginEnabled gates whether new logins are accepted (admin maintenance
	// toggle). nil means always allowed.
	loginEnabled func(context.Context) bool
}

// SetLoginGate installs a predicate consulted before issuing a new session, so
// an admin can pause logins without restarting the server.
func (g *GitHubAuth) SetLoginGate(fn func(context.Context) bool) { g.loginEnabled = fn }

// loginsAllowed reports whether new logins are currently accepted.
func (g *GitHubAuth) loginsAllowed(ctx context.Context) bool {
	return g.loginEnabled == nil || g.loginEnabled(ctx)
}

// NewGitHubAuth builds the GitHub OAuth handler. If clientID/secret are empty the
// handler still mounts but returns 503 so the app runs without credentials.
func NewGitHubAuth(clientID, secret, publicBaseURL, frontendURL string, svc *Service, sessions *Sessions) *GitHubAuth {
	return &GitHubAuth{
		cfg: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: secret,
			Endpoint:     github.Endpoint,
			RedirectURL:  publicBaseURL + "/auth/github/callback",
			Scopes:       []string{"read:user"},
		},
		svc:         svc,
		sessions:    sessions,
		frontendURL: frontendURL,
		configured:  clientID != "" && secret != "",
	}
}

// Login redirects the user to GitHub's consent screen.
func (g *GitHubAuth) Login(w http.ResponseWriter, r *http.Request) {
	if !g.configured {
		http.Error(w, `{"error":"OAUTH_NOT_CONFIGURED"}`, http.StatusServiceUnavailable)
		return
	}
	if !g.loginsAllowed(r.Context()) {
		http.Redirect(w, r, g.frontendURL+"/?error=login_disabled", http.StatusFound)
		return
	}
	state, err := randomToken()
	if err != nil {
		http.Error(w, `{"error":"INTERNAL"}`, http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookie,
		Value:    state,
		Path:     "/auth/github",
		HttpOnly: true,
		Secure:   g.sessions.secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(10 * time.Minute),
	})
	http.Redirect(w, r, g.cfg.AuthCodeURL(state), http.StatusFound)
}

// Callback completes the flow: validates state, exchanges the code, loads the
// GitHub profile, upserts the player, and issues a session.
func (g *GitHubAuth) Callback(w http.ResponseWriter, r *http.Request) {
	if !g.configured {
		http.Error(w, `{"error":"OAUTH_NOT_CONFIGURED"}`, http.StatusServiceUnavailable)
		return
	}
	ctx := r.Context()
	if !g.loginsAllowed(ctx) {
		http.Redirect(w, r, g.frontendURL+"/?error=login_disabled", http.StatusFound)
		return
	}

	stateC, err := r.Cookie(stateCookie)
	// Clear the state cookie up front: it is single-use and must not survive a
	// failed, replayed, or successful callback.
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Path: "/auth/github", MaxAge: -1})
	if err != nil || stateC.Value == "" || stateC.Value != r.URL.Query().Get("state") {
		http.Error(w, `{"error":"BAD_STATE"}`, http.StatusBadRequest)
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, `{"error":"NO_CODE"}`, http.StatusBadRequest)
		return
	}

	tok, err := g.cfg.Exchange(ctx, code)
	if err != nil {
		http.Error(w, `{"error":"EXCHANGE_FAILED"}`, http.StatusBadGateway)
		return
	}

	ghUser, err := fetchGitHubUser(ctx, g.cfg.Client(ctx, tok))
	if err != nil {
		http.Error(w, `{"error":"PROFILE_FETCH_FAILED"}`, http.StatusBadGateway)
		return
	}

	player, err := g.svc.upsertPlayerFromGitHub(ctx, ghUser)
	if err != nil {
		http.Error(w, `{"error":"PERSIST_FAILED"}`, http.StatusInternalServerError)
		return
	}

	sessTok, err := g.sessions.Create(ctx, player.ID)
	if err != nil {
		http.Error(w, `{"error":"SESSION_FAILED"}`, http.StatusInternalServerError)
		return
	}
	g.sessions.SetCookie(w, sessTok)

	http.Redirect(w, r, g.frontendURL, http.StatusFound)
}

// Logout destroys the current session.
func (g *GitHubAuth) Logout(w http.ResponseWriter, r *http.Request) {
	if tok := tokenFromRequest(r); tok != "" {
		_ = g.sessions.Destroy(r.Context(), tok)
	}
	g.sessions.ClearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func fetchGitHubUser(ctx context.Context, c *http.Client) (githubUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return githubUser{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.Do(req)
	if err != nil {
		return githubUser{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return githubUser{}, fmt.Errorf("github user api: status %d", resp.StatusCode)
	}
	var u githubUser
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return githubUser{}, err
	}
	if u.ID == 0 {
		return githubUser{}, fmt.Errorf("github user api: empty id")
	}
	return u, nil
}
