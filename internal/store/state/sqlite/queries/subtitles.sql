-- name: ListSubtitleChoices :many
SELECT * FROM subtitle_choice WHERE target_id = sqlc.arg(target_id) ORDER BY language;

-- name: ConfirmSubtitleChoice :exec
INSERT INTO subtitle_choice (target_id, scope, language, file, confirmed, updated_at)
VALUES (sqlc.arg(target_id), sqlc.arg(scope), sqlc.arg(language), sqlc.arg(file), 1, sqlc.arg(updated_at))
ON CONFLICT (target_id, language) DO UPDATE SET
    scope = excluded.scope, file = excluded.file, confirmed = 1, updated_at = excluded.updated_at;

-- name: SuggestSubtitleChoice :execrows
INSERT INTO subtitle_choice (target_id, scope, language, file, confirmed, updated_at)
VALUES (sqlc.arg(target_id), sqlc.arg(scope), sqlc.arg(language), sqlc.arg(file), 0, sqlc.arg(updated_at))
ON CONFLICT (target_id, language) DO UPDATE SET
    scope = excluded.scope, file = excluded.file, updated_at = excluded.updated_at
WHERE subtitle_choice.confirmed = 0;

-- name: ListSyncAnchors :many
SELECT at_ms, offset_ms, mode FROM subtitle_sync
WHERE video_id = sqlc.arg(video_id) AND file = sqlc.arg(file)
ORDER BY at_ms;

-- name: DeleteSyncAnchors :exec
DELETE FROM subtitle_sync WHERE video_id = sqlc.arg(video_id) AND file = sqlc.arg(file);

-- name: InsertSyncAnchor :exec
INSERT INTO subtitle_sync (video_id, file, at_ms, offset_ms, mode)
VALUES (sqlc.arg(video_id), sqlc.arg(file), sqlc.arg(at_ms), sqlc.arg(offset_ms), sqlc.arg(mode));

-- name: GetAudioChoice :one
SELECT track_idx FROM audio_choice WHERE profile_id = sqlc.arg(profile_id) AND video_id = sqlc.arg(video_id);

-- name: SetAudioChoice :exec
INSERT INTO audio_choice (profile_id, video_id, track_idx)
VALUES (sqlc.arg(profile_id), sqlc.arg(video_id), sqlc.arg(track_idx))
ON CONFLICT (profile_id, video_id) DO UPDATE SET track_idx = excluded.track_idx;

-- name: AddSubtitleRequest :one
INSERT INTO subtitle_requests (video_id, language, status, requested_at, updated_at)
VALUES (sqlc.arg(video_id), sqlc.arg(language), 'queued', sqlc.arg(now), sqlc.arg(now))
RETURNING *;

-- name: ListSubtitleRequests :many
SELECT * FROM subtitle_requests WHERE status = sqlc.arg(status) ORDER BY requested_at, id;

-- name: UpdateSubtitleRequest :execrows
UPDATE subtitle_requests SET status = sqlc.arg(status), message = sqlc.arg(message), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: GetUsage :one
SELECT downloads FROM subtitle_account_usage WHERE account = sqlc.arg(account) AND day = sqlc.arg(day);

-- name: IncrementUsage :exec
INSERT INTO subtitle_account_usage (account, day, downloads) VALUES (sqlc.arg(account), sqlc.arg(day), 1)
ON CONFLICT (account, day) DO UPDATE SET downloads = downloads + 1;

-- name: UsageOn :many
SELECT account, downloads FROM subtitle_account_usage WHERE day = sqlc.arg(day) ORDER BY account;
