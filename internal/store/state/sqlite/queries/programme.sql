-- name: ListProgramme :many
SELECT from_day, place, theme, words, titles FROM programme_rows ORDER BY from_day, place;

-- name: ClearProgrammeAfter :exec
DELETE FROM programme_rows WHERE from_day > sqlc.arg(day);

-- name: AddProgrammeRow :exec
INSERT INTO programme_rows (from_day, place, theme, words, titles)
VALUES (sqlc.arg(from_day), sqlc.arg(place), sqlc.arg(theme), sqlc.arg(words), sqlc.arg(titles));
