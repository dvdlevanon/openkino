-- Where a bio comes from: an encyclopedia article's link, or '' for the
-- people provider's own.
ALTER TABLE person_bios ADD COLUMN source TEXT NOT NULL DEFAULT '';
