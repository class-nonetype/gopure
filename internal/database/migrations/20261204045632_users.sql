-- +goose Up
CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    username      text NOT NULL,
    email         text NOT NULL,
    password      text NOT NULL, -- guarda el hash argon2, nunca la clave en texto plano
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_username_key UNIQUE (username),
    CONSTRAINT users_email_key UNIQUE (email),
    CONSTRAINT users_username_format CHECK (username ~ '^[a-z0-9_]{3,30}$'),
    CONSTRAINT users_email_lowercase CHECK (email = lower(email))
);

-- +goose Down
DROP TABLE users;
