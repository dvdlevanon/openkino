-- Writes, used by build (into a fresh database) and by subtitle "find more".

-- name: DeleteTitle :exec
DELETE FROM titles WHERE id = sqlc.arg(id);

-- name: InsertTitle :exec
INSERT INTO titles (id, kind, slug, title, original_title, year, runtime_min, overview, folder, added_at, poster, backdrop, tmdb_id)
VALUES (sqlc.arg(id), sqlc.arg(kind), sqlc.arg(slug), sqlc.arg(title), sqlc.arg(original_title), sqlc.narg(year), sqlc.narg(runtime_min),
        sqlc.arg(overview), sqlc.arg(folder), sqlc.arg(added_at), sqlc.narg(poster), sqlc.narg(backdrop), sqlc.narg(tmdb_id));

-- name: InsertEpisode :exec
INSERT INTO episodes (id, series_id, season, number, title, overview, runtime_min, folder, still, imdb_id, tmdb_id)
VALUES (sqlc.arg(id), sqlc.arg(series_id), sqlc.arg(season), sqlc.arg(number), sqlc.arg(title), sqlc.arg(overview),
        sqlc.narg(runtime_min), sqlc.arg(folder), sqlc.narg(still), sqlc.narg(imdb_id), sqlc.narg(tmdb_id));

-- name: InsertVideo :exec
INSERT INTO videos (id, title_id, episode_id, file, duration_ms, width, height, hdr, size_bytes,
                    container, video_codec, bit_depth, fps, source_name, source_size,
                    profile, pix_fmt, chroma, color_primaries, color_transfer, color_space, color_range,
                    mastering_max, mastering_min, max_cll, max_fall, dolby_vision)
VALUES (sqlc.arg(id), sqlc.arg(title_id), sqlc.narg(episode_id), sqlc.arg(file), sqlc.arg(duration_ms),
        sqlc.arg(width), sqlc.arg(height), sqlc.arg(hdr), sqlc.arg(size_bytes),
        sqlc.arg(container), sqlc.arg(video_codec), sqlc.arg(bit_depth), sqlc.arg(fps), sqlc.arg(source_name), sqlc.arg(source_size),
        sqlc.arg(profile), sqlc.arg(pix_fmt), sqlc.arg(chroma), sqlc.arg(color_primaries), sqlc.arg(color_transfer),
        sqlc.arg(color_space), sqlc.arg(color_range), sqlc.arg(mastering_max), sqlc.arg(mastering_min),
        sqlc.arg(max_cll), sqlc.arg(max_fall), sqlc.arg(dolby_vision));

-- name: InsertAudioTrack :exec
INSERT INTO audio_tracks (video_id, idx, language, label, channels, codec, layout, sample_rate, bit_rate)
VALUES (sqlc.arg(video_id), sqlc.arg(idx), sqlc.arg(language), sqlc.arg(label), sqlc.arg(channels), sqlc.arg(codec),
        sqlc.arg(layout), sqlc.arg(sample_rate), sqlc.arg(bit_rate));

-- name: UpsertSubtitle :exec
INSERT INTO subtitles (video_id, file, language, source, source_id, score)
VALUES (sqlc.arg(video_id), sqlc.arg(file), sqlc.arg(language), sqlc.arg(source), sqlc.arg(source_id), sqlc.arg(score))
ON CONFLICT (video_id, file) DO UPDATE SET
    language = excluded.language, source = excluded.source, source_id = excluded.source_id, score = excluded.score;

-- name: DeleteSubtitles :exec
DELETE FROM subtitles WHERE video_id = sqlc.arg(video_id);

-- name: UpsertGenre :exec
INSERT INTO genres (id, name) VALUES (sqlc.arg(id), sqlc.arg(name))
ON CONFLICT (id) DO UPDATE SET name = excluded.name;

-- name: InsertTitleGenre :exec
INSERT INTO title_genres (title_id, genre_id) VALUES (sqlc.arg(title_id), sqlc.arg(genre_id));

-- name: UpsertPerson :exec
INSERT INTO people (id, name, bio, photo, tmdb_id)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(bio), sqlc.narg(photo), sqlc.narg(tmdb_id))
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name, bio = excluded.bio, photo = excluded.photo, tmdb_id = excluded.tmdb_id;

-- name: InsertCredit :exec
INSERT INTO credits (title_id, person_id, role, character, billing_order)
VALUES (sqlc.arg(title_id), sqlc.arg(person_id), sqlc.arg(role), sqlc.arg(character), sqlc.arg(billing_order));

-- name: UpsertCompany :exec
INSERT INTO companies (id, name, logo) VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.narg(logo))
ON CONFLICT (id) DO UPDATE SET name = excluded.name, logo = excluded.logo;

-- name: InsertTitleCompany :exec
INSERT INTO title_companies (title_id, company_id) VALUES (sqlc.arg(title_id), sqlc.arg(company_id));

-- name: UpsertIDMapping :exec
INSERT INTO id_mappings (ok_id, imdb_id) VALUES (sqlc.arg(ok_id), sqlc.arg(imdb_id))
ON CONFLICT (ok_id) DO UPDATE SET imdb_id = excluded.imdb_id;

-- name: UpsertSearchDoc :exec
INSERT INTO search_docs (kind, ref_id, name, alt) VALUES (sqlc.arg(kind), sqlc.arg(ref_id), sqlc.arg(name), sqlc.arg(alt))
ON CONFLICT (kind, ref_id) DO UPDATE SET name = excluded.name, alt = excluded.alt;

-- name: DeleteSearchDoc :exec
DELETE FROM search_docs WHERE kind = sqlc.arg(kind) AND ref_id = sqlc.arg(ref_id);

-- name: InsertTitleLang :exec
INSERT INTO title_langs (title_id, language, title, overview, poster)
VALUES (sqlc.arg(title_id), sqlc.arg(language), sqlc.arg(title), sqlc.arg(overview), sqlc.arg(poster));

-- name: InsertEpisodeLang :exec
INSERT INTO episode_langs (episode_id, language, title, overview)
VALUES (sqlc.arg(episode_id), sqlc.arg(language), sqlc.arg(title), sqlc.arg(overview));

-- name: DeletePersonBios :exec
DELETE FROM person_bios WHERE person_id = sqlc.arg(person_id);

-- name: InsertPersonBio :exec
INSERT INTO person_bios (person_id, language, bio, source) VALUES (sqlc.arg(person_id), sqlc.arg(language), sqlc.arg(bio), sqlc.arg(source));

-- name: InsertFilmCredit :exec
INSERT OR REPLACE INTO filmographies (person_id, tmdb_id, job, billing)
VALUES (sqlc.arg(person_id), sqlc.arg(tmdb_id), sqlc.arg(job), sqlc.arg(billing));

-- name: UpsertOutsideTitle :exec
INSERT OR REPLACE INTO outside_titles (tmdb_id, imdb_id, kind, title, original_title, released, year, votes, rating,
    documentary, card_id, overview, runtime_min, poster, texts)
VALUES (sqlc.arg(tmdb_id), sqlc.arg(imdb_id), sqlc.arg(kind), sqlc.arg(title), sqlc.arg(original_title), sqlc.arg(released),
    sqlc.arg(year), sqlc.arg(votes), sqlc.arg(rating), sqlc.arg(documentary), sqlc.arg(card_id), sqlc.arg(overview),
    sqlc.arg(runtime_min), sqlc.arg(poster), sqlc.arg(texts));

-- name: InsertList :exec
INSERT INTO lists (id, kind, decade, genre, made) VALUES (sqlc.arg(id), sqlc.arg(kind), sqlc.arg(decade), sqlc.arg(genre), sqlc.arg(made));

-- name: InsertListTitle :exec
INSERT INTO list_titles (list_id, rank, imdb_id, kind, title, year, votes, rating)
VALUES (sqlc.arg(list_id), sqlc.arg(rank), sqlc.arg(imdb_id), sqlc.arg(kind), sqlc.arg(title), sqlc.arg(year), sqlc.arg(votes), sqlc.arg(rating));

-- name: InsertTitleTrivia :exec
INSERT INTO title_trivia (title_id, language, doc) VALUES (sqlc.arg(title_id), sqlc.arg(language), sqlc.arg(doc));
