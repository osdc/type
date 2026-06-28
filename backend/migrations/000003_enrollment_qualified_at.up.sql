-- qualified_at records when an enrollment first became eligible to rank. It is
-- the final tie-break after aggregate score and accuracy (design spec §5).
ALTER TABLE enrollments ADD COLUMN qualified_at TIMESTAMPTZ;
