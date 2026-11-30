CREATE TABLE app.users (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username TEXT NOT NULL,
    email CITEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE app.refresh_tokens (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    refresh_hash TEXT NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    
    CONSTRAINT fk_user_id FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE,


    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), 
    expires_at TIMESTAMPTZ NOT NULL,
    revoke_at TIMESTAMPTZ
);

CREATE INDEX refresh_tokens_user_id_inx ON app.refresh_tokens(user_id);