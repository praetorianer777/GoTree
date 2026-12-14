-- +goose Up

-- When the user last signed in, so `gotree users` and the user list can
-- tell active accounts from forgotten ones. Live sessions give the best
-- guess for accounts that signed in before this column existed.
ALTER TABLE users ADD COLUMN last_login_at TEXT;

UPDATE users SET last_login_at = (SELECT max(created_at) FROM sessions WHERE sessions.user_id = users.id);

-- +goose Down
ALTER TABLE users DROP COLUMN last_login_at;
