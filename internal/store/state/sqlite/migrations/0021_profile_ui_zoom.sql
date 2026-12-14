-- How big a profile's web UI is drawn, as a zoom in percent (30 to 400;
-- 100 is normal), in place of three named sizes: small was 90, large 125.
ALTER TABLE profiles ADD COLUMN ui_zoom INTEGER NOT NULL DEFAULT 100 CHECK (ui_zoom BETWEEN 30 AND 400);
UPDATE profiles SET ui_zoom = CASE ui_size WHEN 'small' THEN 90 WHEN 'large' THEN 125 ELSE 100 END;
ALTER TABLE profiles DROP COLUMN ui_size;
