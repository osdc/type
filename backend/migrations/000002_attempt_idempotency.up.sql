-- Idempotency key for credit reservation: a client-supplied token makes
-- reserve/commit idempotent per (enrollment, key), so a duplicate or replayed
-- request can't double-spend a credit (design spec §3). NULLs are distinct in a
-- Postgres unique index, so heat attempts created without a key are unaffected.
ALTER TABLE attempts ADD COLUMN idempotency_key TEXT;
CREATE UNIQUE INDEX idx_attempts_enrollment_idem
    ON attempts(enrollment_id, idempotency_key);
