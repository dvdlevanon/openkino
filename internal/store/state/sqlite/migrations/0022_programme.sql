-- The simple mode's programme: its rows past, on and to come. A row is on
-- from its day until the next one of its place starts.
CREATE TABLE programme_rows (
    from_day TEXT    NOT NULL,   -- YYYY-MM-DD
    place    INTEGER NOT NULL,
    theme    TEXT    NOT NULL,
    words    TEXT    NOT NULL,   -- JSON: its name and line by interface language
    titles   TEXT    NOT NULL,   -- JSON: title ids, in order
    PRIMARY KEY (from_day, place)
) STRICT, WITHOUT ROWID;
