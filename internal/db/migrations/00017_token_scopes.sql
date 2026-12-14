-- +goose Up

-- Scopes replace the read/edit role of API tokens: a space-separated list
-- such as "persons:read stories:write" (see store.Scope). Without private,
-- a token sees no private stories and only the names of living people;
-- with own_only, it may change and delete only what it created itself.
ALTER TABLE api_tokens ADD COLUMN scopes TEXT NOT NULL DEFAULT '';
ALTER TABLE api_tokens ADD COLUMN private INTEGER NOT NULL DEFAULT 0 CHECK (private IN (0, 1));
ALTER TABLE api_tokens ADD COLUMN own_only INTEGER NOT NULL DEFAULT 0 CHECK (own_only IN (0, 1));

-- Existing tokens keep what they could do: read tokens read everything,
-- edit tokens change everything, and both see private data as before.
UPDATE api_tokens SET private = 1, scopes = CASE role
    WHEN 'edit' THEN 'changes:read events:write export:read families:write heirlooms:write import:write media:write persons:write places:write research:write sources:write stories:write tree:write'
    ELSE 'changes:read events:read export:read families:read heirlooms:read media:read persons:read places:read research:read sources:read stories:read tree:read'
END;

ALTER TABLE api_tokens DROP COLUMN role;

-- The token a story or medium was sent with, for tokens limited to their
-- own content. NULL for everything made in the browser or imported.
ALTER TABLE stories ADD COLUMN created_by_token INTEGER REFERENCES api_tokens (id) ON DELETE SET NULL;
ALTER TABLE media ADD COLUMN created_by_token INTEGER REFERENCES api_tokens (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE media DROP COLUMN created_by_token;
ALTER TABLE stories DROP COLUMN created_by_token;

ALTER TABLE api_tokens ADD COLUMN role TEXT NOT NULL DEFAULT 'read' CHECK (role IN ('read', 'edit'));
-- Only a token that could change everything becomes an edit token again.
UPDATE api_tokens SET role = 'edit'
    WHERE scopes = 'changes:read events:write export:read families:write heirlooms:write import:write media:write persons:write places:write research:write sources:write stories:write tree:write';
ALTER TABLE api_tokens DROP COLUMN own_only;
ALTER TABLE api_tokens DROP COLUMN private;
ALTER TABLE api_tokens DROP COLUMN scopes;
