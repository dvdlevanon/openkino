-- name: ListProfiles :many
SELECT * FROM profiles ORDER BY keep_history DESC, name;

-- name: GetProfile :one
SELECT * FROM profiles WHERE id = sqlc.arg(id);

-- name: CreateProfile :one
INSERT INTO profiles (name, color, icon, keep_history, created_at)
VALUES (sqlc.arg(name), sqlc.arg(color), sqlc.arg(icon), sqlc.arg(keep_history), sqlc.arg(created_at))
RETURNING *;

-- name: UpdateProfile :execrows
UPDATE profiles SET name = sqlc.arg(name), color = sqlc.arg(color), icon = sqlc.arg(icon)
WHERE id = sqlc.arg(id);

-- name: SetSubtitleStyle :execrows
UPDATE profiles SET sub_size = sqlc.arg(sub_size), sub_color = sqlc.arg(sub_color),
    sub_outline = sqlc.arg(sub_outline), sub_font = sqlc.arg(sub_font)
WHERE id = sqlc.arg(id);

-- name: SetProfileMetadataLang :execrows
UPDATE profiles SET metadata_lang = sqlc.arg(metadata_lang) WHERE id = sqlc.arg(id);

-- name: SetProfileUILang :execrows
UPDATE profiles SET ui_lang = sqlc.arg(ui_lang) WHERE id = sqlc.arg(id);

-- name: SetProfileTheme :execrows
UPDATE profiles SET theme = sqlc.arg(theme) WHERE id = sqlc.arg(id);

-- name: SetProfileUIZoom :execrows
UPDATE profiles SET ui_zoom = sqlc.arg(ui_zoom) WHERE id = sqlc.arg(id);

-- name: SetProfileHomeSeed :execrows
UPDATE profiles SET home_seed = sqlc.arg(home_seed) WHERE id = sqlc.arg(id);

-- name: SetProfileShow :execrows
UPDATE profiles SET show = sqlc.arg(show) WHERE id = sqlc.arg(id);

-- name: SetProfileKeyboard :execrows
UPDATE profiles SET keyboard = sqlc.arg(keyboard) WHERE id = sqlc.arg(id);

-- name: SetProfileMode :execrows
UPDATE profiles SET mode = sqlc.arg(mode) WHERE id = sqlc.arg(id);
