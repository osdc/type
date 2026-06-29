DROP INDEX IF EXISTS idx_competitions_visibility;
ALTER TABLE competitions DROP COLUMN IF EXISTS visibility;
