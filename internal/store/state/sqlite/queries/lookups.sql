-- name: RecordLookup :exec
INSERT INTO lookups (item_id, kind, language, found, at)
VALUES (sqlc.arg(item_id), sqlc.arg(kind), sqlc.arg(language), sqlc.arg(found), sqlc.arg(at))
ON CONFLICT (item_id, kind, language) DO UPDATE SET found = excluded.found, at = excluded.at;

-- name: GetLookup :one
SELECT * FROM lookups WHERE item_id = sqlc.arg(item_id) AND kind = sqlc.arg(kind) AND language = sqlc.arg(language);
