-- A title's trivia in each metadata language: its facts and encyclopedia
-- article, as meta.json keeps them (JSON). Read one title at a time, for
-- its page; the server does not hold it in memory.
CREATE TABLE title_trivia (
    title_id TEXT NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    language TEXT NOT NULL,
    doc      TEXT NOT NULL,
    PRIMARY KEY (title_id, language)
) STRICT, WITHOUT ROWID;
