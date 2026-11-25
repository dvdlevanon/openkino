-- A profile's colour theme (accent, surfaces and background) in the web
-- UI; '' means the theme of the profile's colour.
ALTER TABLE profiles ADD COLUMN theme TEXT NOT NULL DEFAULT '';
