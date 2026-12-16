-- name: ListProgramme :many
SELECT from_day, place, theme, words, titles FROM programme_rows ORDER BY from_day, place;

-- name: ClearProgrammeAfter :exec
DELETE FROM programme_rows WHERE from_day > sqlc.arg(day);

-- name: AddProgrammeRow :exec
INSERT INTO programme_rows (from_day, place, theme, words, titles)
VALUES (sqlc.arg(from_day), sqlc.arg(place), sqlc.arg(theme), sqlc.arg(words), sqlc.arg(titles));

-- name: SetNotForUs :exec
INSERT INTO not_for_us (title_id, at) VALUES (sqlc.arg(title_id), sqlc.arg(at))
ON CONFLICT (title_id) DO NOTHING;

-- name: DeleteNotForUs :exec
DELETE FROM not_for_us WHERE title_id = sqlc.arg(title_id);

-- name: ListNotForUs :many
SELECT title_id FROM not_for_us ORDER BY title_id;
