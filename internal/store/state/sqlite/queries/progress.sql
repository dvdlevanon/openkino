-- name: GetProgress :one
SELECT * FROM progress WHERE profile_id = sqlc.arg(profile_id) AND video_id = sqlc.arg(video_id);

-- name: SaveProgress :exec
INSERT INTO progress (profile_id, video_id, position_ms, duration_ms, played_ms, watched, updated_at)
VALUES (sqlc.arg(profile_id), sqlc.arg(video_id), sqlc.arg(position_ms), sqlc.arg(duration_ms), sqlc.arg(played_ms), sqlc.arg(watched), sqlc.arg(updated_at))
ON CONFLICT (profile_id, video_id) DO UPDATE SET
    position_ms = excluded.position_ms, duration_ms = excluded.duration_ms, played_ms = excluded.played_ms,
    watched = excluded.watched, updated_at = excluded.updated_at;

-- name: SetWatched :exec
INSERT INTO progress (profile_id, video_id, position_ms, duration_ms, watched, updated_at)
VALUES (sqlc.arg(profile_id), sqlc.arg(video_id), 0, 0, sqlc.arg(watched), sqlc.arg(updated_at))
ON CONFLICT (profile_id, video_id) DO UPDATE SET watched = excluded.watched, updated_at = excluded.updated_at;

-- name: History :many
SELECT * FROM progress WHERE profile_id = sqlc.arg(profile_id)
ORDER BY updated_at DESC, video_id
LIMIT sqlc.arg(max_rows);

-- name: ClearPosition :exec
UPDATE progress SET position_ms = 0, played_ms = 0
WHERE profile_id = sqlc.arg(profile_id) AND video_id = sqlc.arg(video_id);
