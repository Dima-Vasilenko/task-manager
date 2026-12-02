DROP INDEX IF EXISTS idx_refresh_tokens_user_session;

ALTER TABLE app.idempotency_keys
DROP CONSTRAINT chk_request_hash_length;

DROP INDEX IF EXISTS idx_idempotency_keys_expires_at;