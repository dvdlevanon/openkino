-- name: StartJourney :exec
INSERT INTO journey_runs (profile_id, journey_id, started_at)
VALUES (sqlc.arg(profile_id), sqlc.arg(journey_id), sqlc.arg(started_at))
ON CONFLICT (profile_id, journey_id) DO UPDATE SET started_at = excluded.started_at;

-- name: LeaveJourney :exec
DELETE FROM journey_runs WHERE profile_id = sqlc.arg(profile_id) AND journey_id = sqlc.arg(journey_id);

-- name: JourneyRuns :many
SELECT journey_id, started_at FROM journey_runs WHERE profile_id = sqlc.arg(profile_id) ORDER BY journey_id;
