-- name: ListEncodeQueue :many
SELECT video_id FROM encode_queue ORDER BY position, video_id;

-- name: ClearEncodeQueue :exec
DELETE FROM encode_queue;

-- name: AddEncodeQueue :exec
INSERT INTO encode_queue (video_id, position) VALUES (sqlc.arg(video_id), sqlc.arg(position));
