-- Searches of outside sources (subtitles, texts and bios in a language),
-- so refresh does not repeat one that found nothing for 30 days. The last
-- search per item, kind and language.
CREATE TABLE lookups (
    item_id  TEXT    NOT NULL,                  -- video, title or person id
    kind     TEXT    NOT NULL CHECK (kind IN ('subtitles', 'text', 'bio')),
    language TEXT    NOT NULL,                  -- ISO 639-1
    found    INTEGER NOT NULL CHECK (found IN (0, 1)),
    at       INTEGER NOT NULL,                  -- unix seconds
    PRIMARY KEY (item_id, kind, language)
) STRICT, WITHOUT ROWID;
