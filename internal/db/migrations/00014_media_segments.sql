-- +goose Up

-- The timed transcript of a recording, one row per sentence or cue. A
-- table rather than media.extra_json: the segments are many, are replaced
-- together on every import, and are looked up by speaker for the person
-- page, which JSON in the media row could only do by scanning every
-- recording. speaker keeps the name the imported file gave the voice;
-- speaker_person_id is who that is in the tree, once someone says so.
CREATE TABLE media_segments (
    media_id          INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    idx               INTEGER NOT NULL CHECK (idx >= 0),
    start_ms          INTEGER NOT NULL CHECK (start_ms >= 0),
    end_ms            INTEGER NOT NULL CHECK (end_ms >= start_ms),
    text              TEXT NOT NULL CHECK (text <> ''),
    speaker           TEXT NOT NULL DEFAULT '',
    speaker_person_id INTEGER REFERENCES persons (id) ON DELETE SET NULL,
    PRIMARY KEY (media_id, idx)
) STRICT;

CREATE INDEX media_segments_speaker ON media_segments (speaker_person_id) WHERE speaker_person_id IS NOT NULL;

-- Whose voice a recording keeps, apart from whom it mentions
-- (media_links).
CREATE TABLE media_voices (
    media_id  INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    person_id INTEGER NOT NULL REFERENCES persons (id) ON DELETE CASCADE,
    PRIMARY KEY (media_id, person_id)
) STRICT;

CREATE INDEX media_voices_person ON media_voices (person_id);

-- +goose Down
DROP TABLE media_voices;
DROP TABLE media_segments;
