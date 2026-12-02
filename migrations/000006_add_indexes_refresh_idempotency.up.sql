CREATE INDEX idx_refresh_tokens_user_session
ON app.refresh_tokens(user_id, session_id);

ALTER TABLE app.idempotency_keys
ADD CONSTRAINT chk_request_hash_length
CHECK (octet_length(request_hash) = 32);

ADD INDEX idx_idempotency_keys_expires_at
ON app.idempotency_keys(expires_at);