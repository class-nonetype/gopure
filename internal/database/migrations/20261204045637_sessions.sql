-- +goose Up
CREATE TABLE sessions (
    -- guardamos el hash; el token de verdad solo vive en la cookie del usuario
    token_hash bytea PRIMARY KEY,
    -- si se borra el usuario, sus sesiones se van con él
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);
-- para que la limpieza de sesiones vencidas no tenga que recorrer toda la tabla
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

-- +goose Down
DROP TABLE sessions;
