-- Super-admin support: organizer allowlist, user moderation, and global server
-- settings managed from the /admin panel.

-- Organizer access is now an explicit, admin-granted role rather than implicit on
-- first use. `banned` locks a player out of the platform entirely.
ALTER TABLE players
    ADD COLUMN is_organizer BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN banned       BOOLEAN NOT NULL DEFAULT false;

-- Global server settings as a simple key/value store, read on hot paths and
-- edited from the admin panel.
CREATE TABLE server_settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

INSERT INTO server_settings (key, value) VALUES
    ('organizers_enabled',  'true'),
    ('public_feed_enabled', 'true'),
    ('login_enabled',       'true');
