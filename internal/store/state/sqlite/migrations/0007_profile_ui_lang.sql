-- The language of a profile's interface (buttons, menus, messages); ''
-- means languages.default_ui in openkino.yaml.
ALTER TABLE profiles ADD COLUMN ui_lang TEXT NOT NULL DEFAULT '';
