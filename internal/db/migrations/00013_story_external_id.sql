-- +goose Up

-- The id a companion app gives a story, so it can send the story again
-- without making a duplicate. Unique per tree rather than per token: a
-- token can be revoked and replaced, and the app should still find its
-- stories. NULL when the story was not sent with one.
ALTER TABLE stories ADD COLUMN external_id TEXT CHECK (external_id <> '');

CREATE UNIQUE INDEX stories_external_id ON stories (tree_id, external_id) WHERE external_id IS NOT NULL;

-- +goose Down
DROP INDEX stories_external_id;
ALTER TABLE stories DROP COLUMN external_id;
