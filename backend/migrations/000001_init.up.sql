-- Core schema for the speed-typing competition platform (design spec §10).
-- IDs are application-generated, human-readable prefixed strings (e.g. c_… , o_…).

CREATE TABLE players (
    id           TEXT PRIMARY KEY,
    github_id    BIGINT UNIQUE NOT NULL,
    login        TEXT NOT NULL,
    display_name TEXT NOT NULL,
    avatar_url   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE organizers (
    id         TEXT PRIMARY KEY,
    github_id  BIGINT UNIQUE NOT NULL,
    name       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE competitions (
    id                       TEXT PRIMARY KEY,
    organizer_id             TEXT NOT NULL REFERENCES organizers(id),
    name                     TEXT NOT NULL,
    mode                     TEXT NOT NULL CHECK (mode IN ('heat','individual')),
    attempts_n               INT  NOT NULL CHECK (attempts_n >= 1),
    scoring                  TEXT NOT NULL CHECK (scoring IN ('best_of_n','average_of_n')),
    min_attempts_to_qualify  INT  NOT NULL CHECK (min_attempts_to_qualify >= 1),
    prompt_language          TEXT NOT NULL,
    prompt_length_type       TEXT NOT NULL CHECK (prompt_length_type IN ('words','time')),
    prompt_length_value      INT  NOT NULL CHECK (prompt_length_value >= 1),
    accuracy_floor           DOUBLE PRECISION NOT NULL CHECK (accuracy_floor >= 0 AND accuracy_floor <= 1),
    abandon_refund_cap       INT  NOT NULL DEFAULT 2 CHECK (abandon_refund_cap >= 0),
    timing_type              TEXT NOT NULL CHECK (timing_type IN ('scheduled','window')),
    starts_at                TIMESTAMPTZ,
    duration_ms              BIGINT,
    opens_at                 TIMESTAMPTZ,
    closes_at                TIMESTAMPTZ,
    join_code                TEXT NOT NULL UNIQUE,
    status                   TEXT NOT NULL DEFAULT 'draft'
                                  CHECK (status IN ('draft','open','closed','finalized')),
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_competitions_organizer ON competitions(organizer_id);
CREATE INDEX idx_competitions_status ON competitions(status);

-- One row per generated prompt (Monkeytype-style). Referenced by attempts and heats.
CREATE TABLE prompts (
    id           TEXT PRIMARY KEY,
    text         TEXT NOT NULL,
    language     TEXT NOT NULL,
    word_count   INT  NOT NULL,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE enrollments (
    id               TEXT PRIMARY KEY,
    competition_id   TEXT NOT NULL REFERENCES competitions(id),
    player_id        TEXT NOT NULL REFERENCES players(id),
    credits_total    INT  NOT NULL,
    credits_used     INT  NOT NULL DEFAULT 0,
    credits_reserved INT  NOT NULL DEFAULT 0,
    abandons         INT  NOT NULL DEFAULT 0,
    agg_score        DOUBLE PRECISION NOT NULL DEFAULT 0,
    agg_accuracy     DOUBLE PRECISION NOT NULL DEFAULT 0,
    qualified        BOOLEAN NOT NULL DEFAULT false,
    status           TEXT NOT NULL DEFAULT 'active',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (competition_id, player_id)
);

-- A heat is a shared-prompt lobby; live state lives in Redis, this row is the
-- durable anchor for audit/replay and to share one prompt across racers.
CREATE TABLE heats (
    id             TEXT PRIMARY KEY,
    competition_id TEXT NOT NULL REFERENCES competitions(id),
    prompt_id      TEXT NOT NULL REFERENCES prompts(id),
    status         TEXT NOT NULL DEFAULT 'lobby',
    started_at     TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_heats_competition ON heats(competition_id);

CREATE TABLE attempts (
    id              TEXT PRIMARY KEY,
    enrollment_id   TEXT NOT NULL REFERENCES enrollments(id),
    competition_id  TEXT NOT NULL REFERENCES competitions(id),
    player_id       TEXT NOT NULL REFERENCES players(id),
    prompt_id       TEXT REFERENCES prompts(id),
    heat_id         TEXT REFERENCES heats(id),
    state           TEXT NOT NULL DEFAULT 'reserved'
                         CHECK (state IN ('reserved','committed','forfeited')),
    wpm             DOUBLE PRECISION,
    accuracy        DOUBLE PRECISION,
    score           DOUBLE PRECISION,
    verdict         TEXT CHECK (verdict IN ('accepted','flagged','rejected')),
    anticheat_score DOUBLE PRECISION,
    held            BOOLEAN NOT NULL DEFAULT false,   -- top-N placement held for review
    started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    committed_at    TIMESTAMPTZ
);

CREATE INDEX idx_attempts_enrollment ON attempts(enrollment_id);
CREATE INDEX idx_attempts_competition ON attempts(competition_id);
CREATE INDEX idx_attempts_player ON attempts(player_id);
CREATE INDEX idx_attempts_heat ON attempts(heat_id);

-- Compressed raw stream per committed run: the trust anchor for human replay.
CREATE TABLE runs_audit (
    attempt_id      TEXT PRIMARY KEY REFERENCES attempts(id),
    keystrokes_blob BYTEA NOT NULL,
    arrivals_blob   BYTEA NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
