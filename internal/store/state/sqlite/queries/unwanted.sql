-- name: SetUnwanted :exec
INSERT INTO unwanted (title_id, at) VALUES (sqlc.arg(title_id), sqlc.arg(at))
ON CONFLICT (title_id) DO NOTHING;

-- name: DeleteUnwanted :exec
DELETE FROM unwanted WHERE title_id = sqlc.arg(title_id);

-- name: ListUnwanted :many
SELECT title_id, at FROM unwanted ORDER BY title_id;
