# type — Speed Typing Competition Platform

A Monkeytype-style competitive typing platform. **The client renders pixels and
captures keystrokes; the server owns the prompt, the clock, and the score.** Every
run gets a freshly generated random prompt, so there's no prompt-leak surface and
attempts are statistically comparable.

- **Individual mode** — solo async runs against a running leaderboard.
- **Heat mode** — rolling live lobbies (≤16) with a synchronized countdown and a
  2 Hz live race board.

## Stack

| Layer | Tech |
|---|---|
| Backend | Go — chi, pgx, **sqlc**, coder/websocket, go-redis |
| Frontend | SvelteKit (Svelte 5) |
| Data | PostgreSQL + Redis (docker-compose) |
| Auth | GitHub OAuth (both organizers and players) |

## Prerequisites

- Go 1.24+, Node 20+ with pnpm, Docker + docker-compose
- A GitHub OAuth app (callback `http://localhost:8080/auth/github/callback`)

## Setup

```bash
cp .env.example .env          # then fill GITHUB_CLIENT_ID / GITHUB_CLIENT_SECRET
make up                       # start Postgres + Redis (+ Adminer on :8081)
make migrate                  # apply schema
```

## Run (two terminals)

```bash
make run        # Go API + WS gateway on :8080
make fe-dev     # SvelteKit dev server on :5173 (proxies /api, /auth, /ws -> :8080)
```

Open http://localhost:5173. Sign in with GitHub, create a competition in the
organizer console, open it, then share the join code.

### Dev login (no GitHub)

For local testing without OAuth, start the server with `DEV_AUTH=true` and
`POST /auth/dev-login` to get a session cookie for a synthetic player.

## Tests

```bash
make test       # all Go unit + integration tests (integration tests skip if
                # Postgres/Redis aren't reachable)
cd frontend && pnpm check && pnpm build
```

## Layout

```
backend/
  cmd/server      API + WS gateway          cmd/migrate   migration runner
  internal/
    auth          GitHub OAuth + sessions   competition   CRUD, config, lifecycle
    prompt        wordlist generator        enrollment    credit ledger
    run           WS engine + heat manager  anticheat     gate / envelope / fingerprint
    scoring       net WPM + aggregation     leaderboard   board + aggregation
    review        organizer anti-cheat review
    audit         compressed run replay     wordlists     embedded word sources
frontend/         SvelteKit app (organizer console + player client)
```

## How it works (key invariants)

- **Credit ledger** (`enrollment`): reserve → commit / release, idempotent per
  `(enrollment, idempotency key)` so retries never double-spend. Rejected runs
  still burn the credit.
- **Anti-cheat** (`anticheat`): a deterministic gate (text/duration/interval
  floors, no pre-start keys) plus a load-bearing arrival-**envelope** check
  (`clientMaxT ≤ serverElapsed + 750 ms`) that defeats a fabricated all-at-once
  timeline. Probabilistic scorers *flag* (never reject); a cross-attempt timing
  fingerprint catches bots whose cadence is identical across different texts.
- **Scoring** (`scoring`): net WPM `(correct_chars/5)/minutes`; accuracy below
  the floor scores 0. Best-of-N or average-of-N with qualify gating and
  accuracy / earliest-qualifying tie-breaks.
- **Audit** (`runs_audit`): every committed run's raw keystroke stream is stored
  gzip-compressed for human replay of contested placements.
