-- The language a profile sees titles, overviews, bios and posters in; ''
-- means languages.default_metadata in openkino.yaml.
ALTER TABLE profiles ADD COLUMN metadata_lang TEXT NOT NULL DEFAULT '';
