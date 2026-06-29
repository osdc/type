DROP TABLE IF EXISTS admin_audit_log;

INSERT INTO server_settings (key, value) VALUES ('organizers_enabled', 'true')
    ON CONFLICT (key) DO NOTHING;
DELETE FROM server_settings WHERE key = 'hosting_locked';

DROP INDEX IF EXISTS players_username_key;
ALTER TABLE players
    DROP COLUMN IF EXISTS username,
    DROP COLUMN IF EXISTS github_avatar_url,
    DROP COLUMN IF EXISTS has_custom_avatar,
    DROP COLUMN IF EXISTS banned_reason;
