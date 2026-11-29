-- A profile's journeys: when it last started each (Start, Start again).
-- Progress counts what it watched since.
CREATE TABLE journey_runs (
    profile_id INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    journey_id TEXT    NOT NULL,
    started_at INTEGER NOT NULL,
    PRIMARY KEY (profile_id, journey_id)
) STRICT, WITHOUT ROWID;
