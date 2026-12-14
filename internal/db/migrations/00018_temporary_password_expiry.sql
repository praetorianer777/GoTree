-- +goose Up

-- When a temporary password chosen by an administrator stops working if
-- its user has not replaced it; NULL for passwords without an expiry, such
-- as the bootstrap administrator's from the environment.
ALTER TABLE users ADD COLUMN password_expires_at TEXT;

-- Temporary passwords handed out before they could expire get the usual
-- time from now on.
UPDATE users SET password_expires_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now', '+72 hours')
    WHERE must_change_password = 1;

-- +goose Down
ALTER TABLE users DROP COLUMN password_expires_at;
