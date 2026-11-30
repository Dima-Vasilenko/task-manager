ALTER TABLE app.refresh_tokens
ADD COLUMN session_id UUID;


UPDATE app.refresh_tokens
SET session_id = gen_random_uuid()
WHERE session_id IS NULL;


ALTER TABLE app.refresh_tokens
ALTER COLUMN session_id SET NOT NULL;


ALTER TABLE app.refresh_tokens
ADD COLUMN replaced_by_id BIGINT;


ALTER TABLE app.refresh_tokens
RENAME revoke_at TO revoked_at;


CREATE INDEX inx_refresh_tokens_session_id
ON app.refresh_tokens(session_id);


ALTER TABLE app.refresh_tokens
ADD CONSTRAINT uq_refresh_tekens_id_session
UNIQUE (id, session_id);


ALTER TABLE app.refresh_tokens
ADD CONSTRAINT fk_refresh_tokens_replaced_by
FOREIGN KEY (replaced_by_id, session_id)
REFERENCES app.refresh_tokens(id, session_id); 


ALTER TABLE app.refresh_tokens
ADD CONSTRAINT chk_refresh_tokens_not_self_replaced
CHECK (replaced_by_id IS NULL OR replaced_by_id <> id);