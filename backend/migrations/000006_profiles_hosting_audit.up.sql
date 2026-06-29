-- Profiles, open-hosting model, and an admin audit log.

-- Self-service profile fields. `username` is a unique, user-editable handle
-- (seeded from the GitHub login); `github_avatar_url` preserves the upstream
-- avatar so a custom upload can be reverted; `has_custom_avatar` records whether
-- the player overrode the GitHub avatar so logins don't clobber it.
ALTER TABLE players
    ADD COLUMN username          TEXT,
    ADD COLUMN github_avatar_url TEXT    NOT NULL DEFAULT '',
    ADD COLUMN has_custom_avatar BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN banned_reason     TEXT    NOT NULL DEFAULT '';

-- Backfill existing rows: username from the lower-cased login, and the GitHub
-- avatar mirror from whatever avatar is currently stored. GitHub logins are
-- unique case-insensitively, but historical/synthetic rows may collide once
-- lower-cased, so deduplicate by appending the (unique) id suffix to all but the
-- first occurrence.
WITH ranked AS (
    SELECT id, lower(login) AS base,
           row_number() OVER (PARTITION BY lower(login) ORDER BY created_at, id) AS rn
    FROM players
)
UPDATE players p
SET username = CASE WHEN r.rn = 1 THEN r.base
                    ELSE r.base || '_' || substr(p.id, 3) END,
    github_avatar_url = p.avatar_url
FROM ranked r
WHERE p.id = r.id;

ALTER TABLE players ALTER COLUMN username SET NOT NULL;
CREATE UNIQUE INDEX players_username_key ON players (username);

-- Open-hosting model: a single lock replaces the old organizers_enabled
-- kill-switch. Unlocked (default) => any logged-in user can host; locked => only
-- admin-granted organizers can host.
INSERT INTO server_settings (key, value) VALUES ('hosting_locked', 'false')
    ON CONFLICT (key) DO NOTHING;
DELETE FROM server_settings WHERE key = 'organizers_enabled';

-- Accountability trail for super-admin actions.
CREATE TABLE admin_audit_log (
    id          TEXT PRIMARY KEY,
    action      TEXT NOT NULL,
    target_type TEXT NOT NULL DEFAULT '',
    target_id   TEXT NOT NULL DEFAULT '',
    detail      TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX admin_audit_log_created_at_idx ON admin_audit_log (created_at DESC);
