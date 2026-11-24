-- What the title page's technical details show: the file's container and
-- video stream, each audio track's codec, and the source as it came.
ALTER TABLE videos ADD COLUMN container   TEXT    NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN video_codec TEXT    NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN bit_depth   INTEGER NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN fps         REAL    NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN source_name TEXT    NOT NULL DEFAULT '';   -- the file name it came with
ALTER TABLE videos ADD COLUMN source_size INTEGER NOT NULL DEFAULT 0;
-- Colour: ffprobe's names; HDR10 light levels in nits.
ALTER TABLE videos ADD COLUMN profile         TEXT    NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN pix_fmt         TEXT    NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN chroma          TEXT    NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN color_primaries TEXT    NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN color_transfer  TEXT    NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN color_space     TEXT    NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN color_range     TEXT    NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN mastering_max   REAL    NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN mastering_min   REAL    NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN max_cll         INTEGER NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN max_fall        INTEGER NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN dolby_vision    INTEGER NOT NULL DEFAULT 0;
ALTER TABLE audio_tracks ADD COLUMN codec       TEXT    NOT NULL DEFAULT '';
ALTER TABLE audio_tracks ADD COLUMN layout      TEXT    NOT NULL DEFAULT '';
ALTER TABLE audio_tracks ADD COLUMN sample_rate INTEGER NOT NULL DEFAULT 0;
ALTER TABLE audio_tracks ADD COLUMN bit_rate    INTEGER NOT NULL DEFAULT 0;
