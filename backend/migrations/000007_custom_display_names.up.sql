-- Track display names that were edited locally so GitHub logins don't clobber
-- user profile choices. Existing rows may already contain custom names, so mark
-- them custom to preserve current behavior/data.
ALTER TABLE players
    ADD COLUMN has_custom_display_name BOOLEAN NOT NULL DEFAULT false;

UPDATE players SET has_custom_display_name = true;
