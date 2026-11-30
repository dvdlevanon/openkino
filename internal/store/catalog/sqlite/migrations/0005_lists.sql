-- Shelves: the outside lists (lists/<id>.json), each with its titles in
-- rank order.
CREATE TABLE lists (
    id     TEXT    PRIMARY KEY,
    kind   TEXT    NOT NULL,           -- top, series, decade
    decade INTEGER NOT NULL DEFAULT 0,
    made   INTEGER NOT NULL            -- unix seconds
) STRICT, WITHOUT ROWID;

CREATE TABLE list_titles (
    list_id TEXT    NOT NULL REFERENCES lists (id) ON DELETE CASCADE,
    rank    INTEGER NOT NULL,          -- 1 for the best
    imdb_id TEXT    NOT NULL,
    kind    TEXT    NOT NULL,
    title   TEXT    NOT NULL,
    year    INTEGER NOT NULL DEFAULT 0,
    votes   INTEGER NOT NULL DEFAULT 0,
    rating  REAL    NOT NULL DEFAULT 0,
    PRIMARY KEY (list_id, rank)
) STRICT, WITHOUT ROWID;
