-- Titles the house does not want (Shelves leave them out of the count):
-- for everyone, not per profile.
CREATE TABLE unwanted (
    title_id TEXT    PRIMARY KEY,  -- tt…, or tmdb-<n> without an IMDb id
    at       INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
