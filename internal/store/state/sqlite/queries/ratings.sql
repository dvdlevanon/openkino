-- name: SetRating :exec
INSERT INTO ratings (profile_id, item_id, rating, at)
VALUES (sqlc.arg(profile_id), sqlc.arg(item_id), sqlc.arg(rating), sqlc.arg(at))
ON CONFLICT (profile_id, item_id) DO UPDATE SET rating = excluded.rating, at = excluded.at;

-- name: DeleteRating :exec
DELETE FROM ratings WHERE profile_id = sqlc.arg(profile_id) AND item_id = sqlc.arg(item_id);

-- name: Ratings :many
SELECT item_id, rating, at FROM ratings WHERE profile_id = sqlc.arg(profile_id) ORDER BY item_id;
