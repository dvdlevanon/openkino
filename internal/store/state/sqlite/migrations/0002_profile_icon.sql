-- A profile can show an icon (an emoji) on its colour instead of its
-- initial. '' means the initial.
ALTER TABLE profiles ADD COLUMN icon TEXT NOT NULL DEFAULT '';
