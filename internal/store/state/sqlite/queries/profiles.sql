-- name: ListProfiles :many
SELECT * FROM profiles ORDER BY keep_history DESC, name;

-- name: GetProfile :one
SELECT * FROM profiles WHERE id = sqlc.arg(id);

-- name: CreateProfile :one
INSERT INTO profiles (name, color, keep_history, created_at)
VALUES (sqlc.arg(name), sqlc.arg(color), sqlc.arg(keep_history), sqlc.arg(created_at))
RETURNING *;

-- name: SetSubtitleStyle :execrows
UPDATE profiles SET sub_size = sqlc.arg(sub_size), sub_color = sqlc.arg(sub_color),
    sub_outline = sqlc.arg(sub_outline), sub_font = sqlc.arg(sub_font)
WHERE id = sqlc.arg(id);
