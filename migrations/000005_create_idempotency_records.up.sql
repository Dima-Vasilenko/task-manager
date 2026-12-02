CREATE TABLE app.idempotency_keys (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES app.users(id) ON DELETE CASCADE,
    idempotency_key UUID NOT NULL,
    request_hash BYTEA NOT NULL,
    response_chiphertext BYTEA NOT NULL,
    response_status SMALLINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,

    CONSTRAINT uq_user_id_idempotency_key
        UNIQUE (user_id, idempotency_key),

    CONSTRAINT chk_idempotancy_expiration
        CHECK (expires_at > created_at),

    CONSTRAINT chk_response_status_value
        CHECK (response_status BETWEEN 100 AND 599)
);