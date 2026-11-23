-- The order people gave the encode queue in the UI: titles placed in the
-- library before their video was encoded. Titles not listed come after,
-- oldest first.
CREATE TABLE encode_queue (
    video_id TEXT    PRIMARY KEY,
    position INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
