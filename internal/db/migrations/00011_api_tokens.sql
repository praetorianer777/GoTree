-- +goose Up

-- Tokens for scripts and companion apps, sent as "Authorization: Bearer".
-- Like sessions, only a hash is stored. A token is bound to one tree and
-- acts with at most the role it was created with: read (viewer) or edit
-- (editor), and never more than its user currently has there.
CREATE TABLE api_tokens (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    tree_id      INTEGER NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    name         TEXT NOT NULL CHECK (name <> ''),
    token_hash   BLOB NOT NULL UNIQUE,
    role         TEXT NOT NULL CHECK (role IN ('read', 'edit')),
    created_at   TEXT NOT NULL,
    expires_at   TEXT,
    last_used_at TEXT,
    revoked_at   TEXT
) STRICT;

CREATE INDEX api_tokens_user_tree ON api_tokens (user_id, tree_id, created_at);

-- The name of the token a change was made with; NULL for changes made in
-- the browser. The name is copied, so the log stays readable after the
-- token is revoked or its user deleted.
ALTER TABLE change_log ADD COLUMN token_name TEXT;

-- +goose Down
ALTER TABLE change_log DROP COLUMN token_name;
DROP TABLE api_tokens;
