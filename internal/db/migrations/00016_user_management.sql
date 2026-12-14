-- +goose Up

-- kind 'service' is an account for an app: it has no usable password and
-- acts only through API tokens an administrator creates for it.
ALTER TABLE users ADD COLUMN kind TEXT NOT NULL DEFAULT 'person' CHECK (kind IN ('person', 'service'));
-- A disabled account cannot sign in, and its sessions and tokens stop
-- working; enabling it again brings the tokens back.
ALTER TABLE users ADD COLUMN disabled_at TEXT;
-- Set when an administrator chose the password, so the user picks their own
-- after signing in.
ALTER TABLE users ADD COLUMN must_change_password INTEGER NOT NULL DEFAULT 0 CHECK (must_change_password IN (0, 1));

-- Single-use links to choose a password: an invitation for a new account or
-- a reset for an existing one. Only a hash is stored, like for sessions; a
-- user has at most one link, and a new one replaces it.
CREATE TABLE account_links (
    user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    token_hash BLOB NOT NULL UNIQUE,
    purpose    TEXT NOT NULL CHECK (purpose IN ('invite', 'reset')),
    created_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;

-- Changes to accounts belong to the instance, not to a tree, so the change
-- log's tree becomes optional. SQLite cannot drop NOT NULL in place.
CREATE TABLE change_log_new (
    id          INTEGER PRIMARY KEY,
    tree_id     INTEGER REFERENCES trees (id) ON DELETE CASCADE,
    user_id     INTEGER REFERENCES users (id) ON DELETE SET NULL,
    entity_type TEXT NOT NULL,
    entity_id   INTEGER NOT NULL,
    action      TEXT NOT NULL CHECK (action IN ('create', 'update', 'delete')),
    before_json TEXT CHECK (before_json IS NULL OR json_valid(before_json)),
    after_json  TEXT CHECK (after_json IS NULL OR json_valid(after_json)),
    at          TEXT NOT NULL,
    token_name  TEXT
) STRICT;
INSERT INTO change_log_new (id, tree_id, user_id, entity_type, entity_id, action, before_json, after_json, at, token_name)
    SELECT id, tree_id, user_id, entity_type, entity_id, action, before_json, after_json, at, token_name FROM change_log;
DROP TABLE change_log;
ALTER TABLE change_log_new RENAME TO change_log;
CREATE INDEX change_log_entity ON change_log (entity_type, entity_id);
CREATE INDEX change_log_tree_at ON change_log (tree_id, at);

-- +goose Down
CREATE TABLE change_log_old (
    id          INTEGER PRIMARY KEY,
    tree_id     INTEGER NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    user_id     INTEGER REFERENCES users (id) ON DELETE SET NULL,
    entity_type TEXT NOT NULL,
    entity_id   INTEGER NOT NULL,
    action      TEXT NOT NULL CHECK (action IN ('create', 'update', 'delete')),
    before_json TEXT CHECK (before_json IS NULL OR json_valid(before_json)),
    after_json  TEXT CHECK (after_json IS NULL OR json_valid(after_json)),
    at          TEXT NOT NULL,
    token_name  TEXT
) STRICT;
INSERT INTO change_log_old (id, tree_id, user_id, entity_type, entity_id, action, before_json, after_json, at, token_name)
    SELECT id, tree_id, user_id, entity_type, entity_id, action, before_json, after_json, at, token_name FROM change_log
    WHERE tree_id IS NOT NULL;
DROP TABLE change_log;
ALTER TABLE change_log_old RENAME TO change_log;
CREATE INDEX change_log_entity ON change_log (entity_type, entity_id);
CREATE INDEX change_log_tree_at ON change_log (tree_id, at);

DROP TABLE account_links;
ALTER TABLE users DROP COLUMN must_change_password;
ALTER TABLE users DROP COLUMN disabled_at;
ALTER TABLE users DROP COLUMN kind;
