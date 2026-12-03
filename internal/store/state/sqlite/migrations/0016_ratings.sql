-- A profile's ratings, 1 to 10: of a movie, a series as a whole, or an
-- episode (by its id). A rating is about the film, not the file, so a
-- redo keeps it.
CREATE TABLE ratings (
    profile_id INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    item_id    TEXT    NOT NULL,
    rating     INTEGER NOT NULL CHECK (rating BETWEEN 1 AND 10),
    at         INTEGER NOT NULL,
    PRIMARY KEY (profile_id, item_id)
) STRICT, WITHOUT ROWID;
