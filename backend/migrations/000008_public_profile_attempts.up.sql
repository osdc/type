CREATE INDEX idx_attempts_public_profile_history
ON attempts (player_id, committed_at DESC)
WHERE state = 'committed' AND verdict = 'accepted';
