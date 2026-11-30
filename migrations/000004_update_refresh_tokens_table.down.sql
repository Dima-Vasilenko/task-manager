ALTER TABLE app.refresh_tokens
DROP CONSTRAINT uq_refresh_tekens_id_session;

ALTER TABLE app.refresh_tokens
DROP CONSTRAINT fk_refresh_tokens_replaced_by;

ALTER TABLE app.refresh_tokens
DROP CONSTRAINT chk_refresh_tokens_not_self_replaced;


DROP INDEX IF EXISTS inx_refresh_tokens_session_id;

ALTER TABLE app.refresh_tokens
DROP COLUMN session_id;

ALTER TABLE app.refresh_tokens
DROP COLUMN replaced_by_id;

ALTER TABLE app.refresh_tokens
RENAME revoked_at TO revoke_at;

