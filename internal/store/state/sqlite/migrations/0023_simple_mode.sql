-- Which openkino a profile sees: '' simple mode (the default), or
-- 'advanced'.
ALTER TABLE profiles ADD COLUMN mode TEXT NOT NULL DEFAULT '';

-- Titles the house said are not for it: the simple mode's programme never
-- offers them. For everyone, not per profile.
CREATE TABLE not_for_us (
    title_id TEXT    PRIMARY KEY,
    at       INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
