-- Shelves: the films people made, from people/<id>/filmography.json, and
-- titles not in the library: every film of a filmography, with its card
-- (missing/<id>/card.json) when it has one.
CREATE TABLE filmographies (
    person_id TEXT    NOT NULL,
    tmdb_id   INTEGER NOT NULL,
    job       TEXT    NOT NULL,             -- director, producer, actor
    billing   INTEGER NOT NULL DEFAULT 0,   -- as an actor: 1 for the top-billed
    PRIMARY KEY (person_id, tmdb_id, job)
) STRICT, WITHOUT ROWID;

CREATE TABLE outside_titles (
    tmdb_id        INTEGER PRIMARY KEY,
    imdb_id        TEXT    NOT NULL DEFAULT '',
    kind           TEXT    NOT NULL,
    title          TEXT    NOT NULL,
    original_title TEXT    NOT NULL DEFAULT '',
    released       TEXT    NOT NULL DEFAULT '',  -- YYYY-MM-DD
    year           INTEGER NOT NULL DEFAULT 0,
    votes          INTEGER NOT NULL DEFAULT 0,
    rating         REAL    NOT NULL DEFAULT 0,
    documentary    INTEGER NOT NULL DEFAULT 0,
    card_id        TEXT    NOT NULL DEFAULT '',  -- its folder in missing/; '' without a card
    overview       TEXT    NOT NULL DEFAULT '',
    runtime_min    INTEGER NOT NULL DEFAULT 0,
    poster         TEXT    NOT NULL DEFAULT '',  -- file in its card's folder
    texts          TEXT    NOT NULL DEFAULT '{}' -- JSON: language → {title, overview}
) STRICT;
