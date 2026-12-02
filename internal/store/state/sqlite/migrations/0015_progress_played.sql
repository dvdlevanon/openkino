-- How long the profile really played a video, seeks left out: a video
-- counts as started only after a few minutes of it (state.Progress.Started),
-- so opening one to check something does not put it under Continue
-- watching. Before this, a position was all there was: it stands in.
ALTER TABLE progress ADD COLUMN played_ms INTEGER NOT NULL DEFAULT 0 CHECK (played_ms >= 0);
UPDATE progress SET played_ms = position_ms;
