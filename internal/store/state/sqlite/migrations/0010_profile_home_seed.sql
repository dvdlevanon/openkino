-- The seed that orders a profile's home rows; the top bar's shuffle
-- picks a new one.
ALTER TABLE profiles ADD COLUMN home_seed INTEGER NOT NULL DEFAULT 0;
