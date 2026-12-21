CREATE TABLE practice_runs (
    id           TEXT PRIMARY KEY,
    player_id    TEXT NOT NULL REFERENCES players(id),
    prompt_id    TEXT NOT NULL REFERENCES prompts(id),
    length_type  TEXT NOT NULL CHECK (length_type IN ('words', 'time')),
    length_value INT NOT NULL,
    wpm          DOUBLE PRECISION NOT NULL,
    accuracy     DOUBLE PRECISION NOT NULL,
    verdict      TEXT NOT NULL CHECK (verdict IN ('accepted', 'flagged', 'rejected')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_practice_runs_player ON practice_runs (player_id, created_at DESC);
