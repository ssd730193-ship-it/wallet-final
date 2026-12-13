ALTER TABLE users
    ADD COLUMN token_hash bytea UNIQUE,
    ADD COLUMN token_expires_at timestamptz;
