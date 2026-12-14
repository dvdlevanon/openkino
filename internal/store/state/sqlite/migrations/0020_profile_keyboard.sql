-- When a profile's on-screen keyboard opens: '' only from the keyboard
-- button in a text field, 'auto' also whenever a text field gets focus.
ALTER TABLE profiles ADD COLUMN keyboard TEXT NOT NULL DEFAULT '';
