-- +goose Up

-- 00018 gave every unreplaced temporary password an expiry, including the
-- bootstrap administrator's from GOTREE_ADMIN_PASSWORD, which is meant not
-- to expire: once it did, the only administrator was locked out. That
-- account is the first user, and no administrator ever reset it.
UPDATE users SET password_expires_at = NULL
    WHERE id = (SELECT min(id) FROM users)
      AND role = 'admin'
      AND must_change_password = 1
      AND NOT EXISTS (
          SELECT 1 FROM change_log
          WHERE entity_type = 'user' AND entity_id = users.id
            AND json_extract(after_json, '$.password') = 'temporary');

-- +goose Down
SELECT 1;
