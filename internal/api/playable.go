package api

import (
	"slices"

	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// browserVideo are the video codecs every browser plays, and
// browserContainers the files they open. HEVC is left out: many browsers
// cannot play it; nor can they open AVI, MPEG-TS or WMV.
var (
	browserVideo      = []string{"av1", "h264", "vp9", "vp8"}
	browserContainers = []string{"mp4", "mov", "matroska", "webm"}
)

// playable reports whether a browser plays a title now, picture and
// sound: a movie's video, or any one of a series' episodes. A video
// waiting for its encode may not play yet (see plays).
func playable(t *catalog.Title) bool {
	return slices.ContainsFunc(t.Videos, func(v catalog.Video) bool { return plays(&v) })
}

// plays reports whether a browser plays a video: its container and video
// codec, and its first audio track (the one browsers play), if any. An
// unknown codec (an old probe) is taken to play.
func plays(v *catalog.Video) bool {
	if v.Container != "" && !slices.Contains(browserContainers, v.Container) {
		return false
	}
	if v.Codec != "" && !slices.Contains(browserVideo, v.Codec) {
		return false
	}
	if len(v.AudioTracks) > 0 {
		if c := v.AudioTracks[0].Codec; c != "" && !slices.Contains(ingest.BrowserAudio, c) {
			return false
		}
	}
	return true
}
