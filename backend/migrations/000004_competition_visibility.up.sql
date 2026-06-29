-- Public discoverability for competitions. 'unlisted' (default) keeps the existing
-- join-code-only behaviour; 'public' surfaces the competition in the browse feed.
ALTER TABLE competitions
    ADD COLUMN visibility TEXT NOT NULL DEFAULT 'unlisted'
        CHECK (visibility IN ('public', 'unlisted'));

-- Supports the public feed query (visibility + status filter, newest first).
CREATE INDEX idx_competitions_visibility ON competitions(visibility, status);
