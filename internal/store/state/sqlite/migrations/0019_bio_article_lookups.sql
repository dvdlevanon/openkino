-- Lookups also record searches for a person's bio in an encyclopedia
-- (Wikipedia), per metadata language. SQLite cannot change a CHECK
-- constraint, so the table is made again.
CREATE TABLE lookups_new (
    item_id  TEXT    NOT NULL,                  -- video, title or person id
    kind     TEXT    NOT NULL CHECK (kind IN ('subtitles', 'text', 'bio', 'poster', 'card', 'trivia', 'bio-article')),
    language TEXT    NOT NULL,                  -- ISO 639-1, xx: no text (a poster), '' (a card)
    found    INTEGER NOT NULL CHECK (found IN (0, 1)),
    at       INTEGER NOT NULL,                  -- unix seconds
    PRIMARY KEY (item_id, kind, language)
) STRICT, WITHOUT ROWID;
INSERT INTO lookups_new (item_id, kind, language, found, at) SELECT item_id, kind, language, found, at FROM lookups;
DROP TABLE lookups;
ALTER TABLE lookups_new RENAME TO lookups;
