-- Shelves: a genre's list (kind genre) names its genre by id.
ALTER TABLE lists ADD COLUMN genre TEXT NOT NULL DEFAULT '';
