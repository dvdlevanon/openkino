package api

import (
	"slices"

	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// playable reports whether a browser plays a title now, picture and
// sound: a movie's video, or any one of a series' episodes. A video
// waiting for its encode may not play yet (see ingest.Plays).
func playable(t *catalog.Title) bool {
	return slices.ContainsFunc(t.Videos, func(v catalog.Video) bool { return ingest.Plays(&v) })
}
