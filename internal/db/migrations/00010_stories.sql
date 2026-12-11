-- +goose Up

-- Stories and diary entries told in the family's own words. date_raw is
-- kept as typed; date_sort orders and filters them and is NULL when the
-- date does not read as GEDCOM. Private stories are shown only to those
-- who may edit the tree.
CREATE TABLE stories (
    id               INTEGER PRIMARY KEY,
    tree_id          INTEGER NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    title            TEXT NOT NULL CHECK (title <> ''),
    body             TEXT NOT NULL DEFAULT '',
    date_raw         TEXT NOT NULL DEFAULT '',
    date_sort        INTEGER,
    date_exact       INTEGER NOT NULL DEFAULT 0 CHECK (date_exact IN (0, 1)),
    place_id         INTEGER REFERENCES places (id) ON DELETE SET NULL,
    kind             TEXT NOT NULL DEFAULT 'memory'
        CHECK (kind IN ('diary', 'memory', 'anecdote', 'other')),
    mood             TEXT NOT NULL DEFAULT ''
        CHECK (mood IN ('', 'positive', 'negative', 'informative')),
    author_person_id INTEGER REFERENCES persons (id) ON DELETE SET NULL,
    privacy          TEXT NOT NULL DEFAULT 'family' CHECK (privacy IN ('private', 'family')),
    gedcom_xref      TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    created_by       INTEGER REFERENCES users (id) ON DELETE SET NULL,
    updated_by       INTEGER REFERENCES users (id) ON DELETE SET NULL
) STRICT;

CREATE INDEX stories_tree ON stories (tree_id, date_sort);
CREATE INDEX stories_author ON stories (author_person_id);

CREATE TABLE story_links (
    story_id    INTEGER NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('person', 'family', 'event')),
    entity_id   INTEGER NOT NULL,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (story_id, entity_type, entity_id)
) STRICT;

CREATE INDEX story_links_entity ON story_links (entity_type, entity_id);

-- +goose StatementBegin
CREATE TRIGGER persons_unlink_stories AFTER DELETE ON persons BEGIN
    DELETE FROM story_links WHERE entity_type = 'person' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER families_unlink_stories AFTER DELETE ON families BEGIN
    DELETE FROM story_links WHERE entity_type = 'family' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER events_unlink_stories AFTER DELETE ON events BEGIN
    DELETE FROM story_links WHERE entity_type = 'event' AND entity_id = OLD.id;
END;
-- +goose StatementEnd

-- Recordings, photos and citations of stories use the existing link
-- tables; SQLite cannot change a CHECK constraint, so both are rebuilt as
-- in migration 9.
DROP TRIGGER persons_unlink_media;
DROP TRIGGER events_unlink_media;
DROP TRIGGER families_unlink_media;
DROP TRIGGER sources_unlink_media;
DROP TRIGGER heirlooms_unlink_media;
DROP TRIGGER persons_unlink_citations;
DROP TRIGGER events_unlink_citations;
DROP TRIGGER families_unlink_citations;
DROP TRIGGER person_names_unlink_citations;
DROP TRIGGER heirlooms_unlink_citations;

CREATE TABLE media_links_new (
    media_id    INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('person', 'event', 'family', 'source', 'heirloom', 'story')),
    entity_id   INTEGER NOT NULL,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (media_id, entity_type, entity_id)
) STRICT;
INSERT INTO media_links_new SELECT media_id, entity_type, entity_id, sort_order FROM media_links;
DROP TABLE media_links;
ALTER TABLE media_links_new RENAME TO media_links;
CREATE INDEX media_links_entity ON media_links (entity_type, entity_id, sort_order);

CREATE TABLE citation_links_new (
    citation_id   INTEGER NOT NULL REFERENCES citations (id) ON DELETE CASCADE,
    entity_type   TEXT NOT NULL CHECK (entity_type IN ('person', 'event', 'family', 'name', 'heirloom', 'story')),
    entity_id     INTEGER NOT NULL,
    field         TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'accepted' CHECK (status IN ('accepted', 'disputed', 'disproven')),
    status_reason TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (citation_id, entity_type, entity_id, field)
) STRICT;
INSERT INTO citation_links_new SELECT citation_id, entity_type, entity_id, field, status, status_reason FROM citation_links;
DROP TABLE citation_links;
ALTER TABLE citation_links_new RENAME TO citation_links;
CREATE INDEX citation_links_entity ON citation_links (entity_type, entity_id);

-- +goose StatementBegin
CREATE TRIGGER persons_unlink_media AFTER DELETE ON persons BEGIN
    DELETE FROM media_links WHERE entity_type = 'person' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER events_unlink_media AFTER DELETE ON events BEGIN
    DELETE FROM media_links WHERE entity_type = 'event' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER families_unlink_media AFTER DELETE ON families BEGIN
    DELETE FROM media_links WHERE entity_type = 'family' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sources_unlink_media AFTER DELETE ON sources BEGIN
    DELETE FROM media_links WHERE entity_type = 'source' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER heirlooms_unlink_media AFTER DELETE ON heirlooms BEGIN
    DELETE FROM media_links WHERE entity_type = 'heirloom' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER stories_unlink_media AFTER DELETE ON stories BEGIN
    DELETE FROM media_links WHERE entity_type = 'story' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER persons_unlink_citations AFTER DELETE ON persons BEGIN
    DELETE FROM citation_links WHERE entity_type = 'person' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER events_unlink_citations AFTER DELETE ON events BEGIN
    DELETE FROM citation_links WHERE entity_type = 'event' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER families_unlink_citations AFTER DELETE ON families BEGIN
    DELETE FROM citation_links WHERE entity_type = 'family' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER person_names_unlink_citations AFTER DELETE ON person_names BEGIN
    DELETE FROM citation_links WHERE entity_type = 'name' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER heirlooms_unlink_citations AFTER DELETE ON heirlooms BEGIN
    DELETE FROM citation_links WHERE entity_type = 'heirloom' AND entity_id = OLD.id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER stories_unlink_citations AFTER DELETE ON stories BEGIN
    DELETE FROM citation_links WHERE entity_type = 'story' AND entity_id = OLD.id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER stories_unlink_citations;
DROP TRIGGER stories_unlink_media;
DELETE FROM media_links WHERE entity_type = 'story';
DELETE FROM citation_links WHERE entity_type = 'story';
DROP TRIGGER events_unlink_stories;
DROP TRIGGER families_unlink_stories;
DROP TRIGGER persons_unlink_stories;
DROP TABLE story_links;
DROP TABLE stories;
