-- A profile's Watch later list: movies and series it means to watch, and
-- when each was added. A title leaves when the profile has watched it all,
-- or takes it off. It is about the film, not the file, so a redo keeps it.
CREATE TABLE watch_later (
    profile_id INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    title_id   TEXT    NOT NULL,
    at         INTEGER NOT NULL,
    PRIMARY KEY (profile_id, title_id)
) STRICT, WITHOUT ROWID;
