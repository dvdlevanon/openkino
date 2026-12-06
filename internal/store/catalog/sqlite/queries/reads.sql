-- Reads, used by the server and the CLI. The server loads the whole catalog
-- into memory (ListTitleIDs + GetTitle, ListPeople, ListCompanies) and
-- browses there.

-- name: GetTitle :one
SELECT * FROM titles WHERE id = sqlc.arg(id);

-- name: ListEpisodes :many
SELECT * FROM episodes WHERE series_id = sqlc.arg(series_id) ORDER BY season, number;

-- name: ListVideos :many
SELECT * FROM videos WHERE title_id = sqlc.arg(title_id) ORDER BY id;

-- name: ListAudioTracks :many
SELECT * FROM audio_tracks WHERE video_id = sqlc.arg(video_id) ORDER BY idx;

-- name: ListSubtitles :many
SELECT * FROM subtitles WHERE video_id = sqlc.arg(video_id) ORDER BY language, score DESC, file;

-- name: ListTitleGenres :many
SELECT g.id, g.name
FROM title_genres tg JOIN genres g ON g.id = tg.genre_id
WHERE tg.title_id = sqlc.arg(title_id)
ORDER BY g.name;

-- name: ListCredits :many
SELECT c.person_id, p.name, c.role, c.character, c.billing_order
FROM credits c JOIN people p ON p.id = c.person_id
WHERE c.title_id = sqlc.arg(title_id)
ORDER BY c.role, c.billing_order, p.name;

-- name: ListTitleCompanies :many
SELECT co.id, co.name, co.logo
FROM title_companies tc JOIN companies co ON co.id = tc.company_id
WHERE tc.title_id = sqlc.arg(title_id)
ORDER BY co.name;

-- name: GetPerson :one
SELECT * FROM people WHERE id = sqlc.arg(id);

-- name: GetCompany :one
SELECT * FROM companies WHERE id = sqlc.arg(id);

-- name: OKIDForIMDb :one
SELECT ok_id FROM id_mappings WHERE imdb_id = sqlc.arg(imdb_id);

-- name: TitleExists :one
SELECT EXISTS (SELECT 1 FROM titles WHERE id = sqlc.arg(id));

-- name: Search :many
SELECT d.kind, d.ref_id, d.name
FROM search
JOIN search_docs d ON d.id = search.rowid
WHERE search.body MATCH sqlc.arg(query)
ORDER BY bm25(search), d.name
LIMIT sqlc.arg(max_results);

-- name: ListTitleIDs :many
SELECT id FROM titles ORDER BY id;

-- name: ListPeople :many
SELECT * FROM people ORDER BY id;

-- name: ListCompanies :many
SELECT * FROM companies ORDER BY id;

-- name: ListTitleLangs :many
SELECT language, title, overview, poster FROM title_langs WHERE title_id = sqlc.arg(title_id) ORDER BY language;

-- name: ListEpisodeLangs :many
SELECT l.episode_id, l.language, l.title, l.overview FROM episode_langs l
JOIN episodes e ON e.id = l.episode_id
WHERE e.series_id = sqlc.arg(series_id) ORDER BY l.episode_id, l.language;

-- name: ListPersonBios :many
SELECT person_id, language, bio, source FROM person_bios ORDER BY person_id, language;

-- name: ListBiosOf :many
SELECT language, bio, source FROM person_bios WHERE person_id = sqlc.arg(person_id) ORDER BY language;

-- name: ListFilmCredits :many
SELECT * FROM filmographies ORDER BY person_id, tmdb_id, job;

-- name: ListOutsideTitles :many
SELECT * FROM outside_titles ORDER BY tmdb_id;

-- name: ListLists :many
SELECT * FROM lists ORDER BY id;

-- name: ListListTitles :many
SELECT * FROM list_titles ORDER BY list_id, rank;

-- name: ListTitleTrivia :many
SELECT language, doc FROM title_trivia WHERE title_id = sqlc.arg(title_id) ORDER BY language;
