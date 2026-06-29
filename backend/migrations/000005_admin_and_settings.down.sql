DROP TABLE IF EXISTS server_settings;

ALTER TABLE players
    DROP COLUMN IF EXISTS is_organizer,
    DROP COLUMN IF EXISTS banned;
