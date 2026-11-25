-- How big a profile's web UI is drawn (text, icons, everything): small,
-- normal or large; '' means normal.
ALTER TABLE profiles ADD COLUMN ui_size TEXT NOT NULL DEFAULT '';
