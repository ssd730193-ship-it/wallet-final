CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username text UNIQUE NOT NULL CHECK (char_length(username) BETWEEN 1 AND 64),
    password_hash text NOT NULL
);

CREATE TABLE wallets (
    user_id bigint PRIMARY KEY REFERENCES users,
    balance bigint NOT NULL DEFAULT 1000 CHECK (balance >= 0)
);

CREATE TABLE merch (
    name text PRIMARY KEY,
    price bigint NOT NULL CHECK (price > 0)
);

INSERT INTO merch (name, price) VALUES
    ('t-shirt', 80), ('cup', 20), ('book', 50), ('pen', 10),
    ('powerbank', 200), ('hoody', 300), ('umbrella', 200),
    ('socks', 10), ('wallet', 50), ('pink-hoody', 500);

CREATE TABLE inventory (
    user_id bigint NOT NULL REFERENCES users,
    item text NOT NULL REFERENCES merch,
    quantity bigint NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (user_id, item)
);

CREATE TABLE transfers (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sender_id bigint NOT NULL REFERENCES users,
    recipient_id bigint NOT NULL REFERENCES users,
    amount bigint NOT NULL CHECK (amount > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (sender_id <> recipient_id)
);

CREATE INDEX transfers_sent ON transfers (sender_id, id DESC);
CREATE INDEX transfers_received ON transfers (recipient_id, id DESC);
