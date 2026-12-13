-- +goose Up

-- The Immich server a tree draws photos from. The API key is kept here and
-- never sent to the browser.
CREATE TABLE immich_settings (
    tree_id    INTEGER PRIMARY KEY REFERENCES trees (id) ON DELETE CASCADE,
    url        TEXT NOT NULL CHECK (url <> ''),
    api_key    TEXT NOT NULL CHECK (api_key <> ''),
    updated_at TEXT NOT NULL,
    updated_by INTEGER REFERENCES users (id) ON DELETE SET NULL
) STRICT;

-- A person in the tree is one person in Immich, and an Immich person is
-- linked to at most one person per tree. The name is what Immich called
-- them when the link was made.
CREATE TABLE person_immich (
    person_id        INTEGER PRIMARY KEY REFERENCES persons (id) ON DELETE CASCADE,
    tree_id          INTEGER NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    immich_person_id TEXT NOT NULL CHECK (immich_person_id <> ''),
    immich_name      TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    created_by       INTEGER REFERENCES users (id) ON DELETE SET NULL,
    UNIQUE (tree_id, immich_person_id)
) STRICT;

-- The Immich asset a medium was imported from, so the photo grid can tell
-- what is already in the tree.
ALTER TABLE media ADD COLUMN immich_asset_id TEXT;
CREATE INDEX media_immich_asset ON media (tree_id, immich_asset_id) WHERE immich_asset_id IS NOT NULL;

-- Face tags from Immich get their own source. SQLite cannot change a CHECK
-- constraint, so the table is rebuilt with the same ids. Dropping it would
-- clear persons.portrait_region_id through its ON DELETE SET NULL, so the
-- portraits are kept aside and put back.
CREATE TEMP TABLE portrait_regions AS
    SELECT id, portrait_region_id FROM persons WHERE portrait_region_id IS NOT NULL;

CREATE TABLE media_regions_new (
    id        INTEGER PRIMARY KEY,
    media_id  INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    person_id INTEGER REFERENCES persons (id) ON DELETE SET NULL,
    name      TEXT NOT NULL DEFAULT '',
    x         REAL NOT NULL CHECK (x >= 0 AND x <= 1),
    y         REAL NOT NULL CHECK (y >= 0 AND y <= 1),
    w         REAL NOT NULL CHECK (w > 0 AND x + w <= 1.0001),
    h         REAL NOT NULL CHECK (h > 0 AND y + h <= 1.0001),
    source    TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'xmp', 'immich'))
) STRICT;
INSERT INTO media_regions_new SELECT id, media_id, person_id, name, x, y, w, h, source FROM media_regions;
DROP TABLE media_regions;
ALTER TABLE media_regions_new RENAME TO media_regions;
CREATE INDEX media_regions_media ON media_regions (media_id);
CREATE INDEX media_regions_person ON media_regions (person_id);

UPDATE persons SET portrait_region_id = (SELECT portrait_region_id FROM portrait_regions r WHERE r.id = persons.id)
    WHERE id IN (SELECT id FROM portrait_regions);
DROP TABLE portrait_regions;

-- +goose Down
CREATE TEMP TABLE portrait_regions AS
    SELECT id, portrait_region_id FROM persons WHERE portrait_region_id IS NOT NULL;
CREATE TABLE media_regions_old (
    id        INTEGER PRIMARY KEY,
    media_id  INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    person_id INTEGER REFERENCES persons (id) ON DELETE SET NULL,
    name      TEXT NOT NULL DEFAULT '',
    x         REAL NOT NULL CHECK (x >= 0 AND x <= 1),
    y         REAL NOT NULL CHECK (y >= 0 AND y <= 1),
    w         REAL NOT NULL CHECK (w > 0 AND x + w <= 1.0001),
    h         REAL NOT NULL CHECK (h > 0 AND y + h <= 1.0001),
    source    TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'xmp'))
) STRICT;
INSERT INTO media_regions_old SELECT id, media_id, person_id, name, x, y, w, h,
    CASE source WHEN 'immich' THEN 'xmp' ELSE source END FROM media_regions;
DROP TABLE media_regions;
ALTER TABLE media_regions_old RENAME TO media_regions;
CREATE INDEX media_regions_media ON media_regions (media_id);
CREATE INDEX media_regions_person ON media_regions (person_id);
UPDATE persons SET portrait_region_id = (SELECT portrait_region_id FROM portrait_regions r WHERE r.id = persons.id)
    WHERE id IN (SELECT id FROM portrait_regions);
DROP TABLE portrait_regions;

DROP INDEX media_immich_asset;
ALTER TABLE media DROP COLUMN immich_asset_id;
DROP TABLE person_immich;
DROP TABLE immich_settings;
