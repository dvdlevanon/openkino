-- Forgetting a video: everything state.db keeps about it, for redo.

-- name: ForgetProgress :exec
DELETE FROM progress WHERE video_id = ?;

-- name: ForgetSubtitleChoices :exec
DELETE FROM subtitle_choice WHERE target_id = ?;

-- name: ForgetSubtitleSync :exec
DELETE FROM subtitle_sync WHERE video_id = ?;

-- name: ForgetAudioChoice :exec
DELETE FROM audio_choice WHERE video_id = ?;

-- name: ForgetSubtitleRequests :exec
DELETE FROM subtitle_requests WHERE video_id = ?;

-- name: ForgetLookups :exec
DELETE FROM lookups WHERE item_id = ?;

-- name: ForgetEncodeQueue :exec
DELETE FROM encode_queue WHERE video_id = ?;
