-- Baseline schema. IF NOT EXISTS lets databases created before versioned migrations
-- (by GORM AutoMigrate) adopt this version without any change to their data.

-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id            uuid PRIMARY KEY,
    email         text NOT NULL,
    password_hash text NOT NULL,
    created_at    timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON users (email);

CREATE TABLE IF NOT EXISTS documents (
    id           uuid PRIMARY KEY,
    user_id      uuid NOT NULL,
    filename     text NOT NULL,
    content_type text NOT NULL,
    size_bytes   bigint NOT NULL,
    object_key   text NOT NULL,
    status       text NOT NULL DEFAULT 'processing',
    status_note  text,
    created_at   timestamptz
);
CREATE INDEX IF NOT EXISTS idx_documents_user_id ON documents (user_id);

-- +goose Down
DROP TABLE IF EXISTS documents;
DROP TABLE IF EXISTS users;
