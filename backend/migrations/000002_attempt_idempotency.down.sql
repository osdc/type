DROP INDEX IF EXISTS idx_attempts_enrollment_idem;
ALTER TABLE attempts DROP COLUMN IF EXISTS idempotency_key;
