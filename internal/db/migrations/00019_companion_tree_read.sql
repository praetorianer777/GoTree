-- +goose Up

-- The companion app preset now includes tree:read, so an app like Tagebuch
-- can look up the relatives of the account's person (issue #121). Tokens
-- made with the old preset get it too; any other token keeps its scopes.
UPDATE api_tokens SET scopes = 'media:write persons:read stories:write tree:read'
    WHERE scopes = 'media:write persons:read stories:write' AND own_only = 1 AND private = 0;

-- +goose Down
UPDATE api_tokens SET scopes = 'media:write persons:read stories:write'
    WHERE scopes = 'media:write persons:read stories:write tree:read' AND own_only = 1 AND private = 0;
