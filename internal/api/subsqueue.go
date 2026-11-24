package api

import (
	"net/http"
	"time"

	"github.com/dvdlevanon/openkino/internal/ids"
)

// subsQueueItem is a subtitle search waiting to run (subs.sh runs them).
type subsQueueItem struct {
	ID          int64     `json:"id"`
	VideoID     string    `json:"video_id"`
	TitleID     string    `json:"title_id"`
	Kind        string    `json:"kind"` // movie or series: what TitleID is
	Title       string    `json:"title"`
	Season      int       `json:"season,omitempty"`
	Episode     int       `json:"episode,omitempty"`
	Poster      imageView `json:"poster,omitempty"`
	Language    string    `json:"language"`
	RequestedAt time.Time `json:"requested_at"`
	Message     string    `json:"message,omitempty"` // why it waits: the last try's error
}

// getSubtitleQueue lists the queued subtitle searches, oldest first: the
// order subs.sh runs them.
func (s *Server) getSubtitleQueue(w http.ResponseWriter, r *http.Request) {
	reqs, err := s.Ingest.QueuedRequests(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	lib, _ := s.catalog.get(r.Context()) // names and pictures: the queue works without the catalog
	if lib != nil {
		lib = lib.localized(s.langsFor(r))
	}
	out := struct {
		Items []subsQueueItem `json:"items"`
	}{Items: make([]subsQueueItem, 0, len(reqs))}
	for _, q := range reqs {
		it := subsQueueItem{ID: q.ID, VideoID: q.VideoID, TitleID: q.VideoID, Kind: "movie", Title: q.VideoID,
			Language: q.Language, RequestedAt: q.RequestedAt, Message: q.Message}
		if series, season, number, ok := ids.ParseEpisode(q.VideoID); ok {
			it.TitleID, it.Kind, it.Season, it.Episode = series, "series", season, number
		}
		if lib != nil {
			if t, ok := lib.titles[it.TitleID]; ok {
				sum := summary(t, nil)
				it.Title, it.Poster, it.Kind = sum.Title, sum.Poster, sum.Kind
			}
		}
		out.Items = append(out.Items, it)
	}
	writeJSON(w, http.StatusOK, out)
}
