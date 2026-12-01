-- Which titles a profile's lists show: 'playable' (only those this
-- browser plays now) or '' (all).
ALTER TABLE profiles ADD COLUMN show TEXT NOT NULL DEFAULT '';
