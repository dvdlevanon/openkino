-- name: AddLater :exec
INSERT INTO watch_later (profile_id, title_id, at)
VALUES (sqlc.arg(profile_id), sqlc.arg(title_id), sqlc.arg(at))
ON CONFLICT (profile_id, title_id) DO NOTHING;

-- name: RemoveLater :exec
DELETE FROM watch_later WHERE profile_id = sqlc.arg(profile_id) AND title_id = sqlc.arg(title_id);

-- name: Later :many
SELECT title_id, at FROM watch_later WHERE profile_id = sqlc.arg(profile_id) ORDER BY at DESC, title_id;
