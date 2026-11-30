package api

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// Series statuses for a profile.
const (
	seriesNotStarted = "not-started"
	seriesWatching   = "watching"
	seriesFinished   = "finished"
)

// seriesCard is a series on the Series page, with the profile's place in
// it.
type seriesCard struct {
	Title    titleSummary `json:"title"`
	Seasons  int          `json:"seasons"`  // seasons with episodes in the library
	Episodes int          `json:"episodes"` // episodes in the library
	Watched  int          `json:"watched"`  // of them, watched
	Status   string       `json:"status"`   // not-started, watching, finished
	// Next is the episode to play: the first after the last watched (the
	// first for a series not started); none once finished.
	Next *nextEpisodeView `json:"next,omitempty"`
	// LastWatched is the profile's latest activity in the series.
	LastWatched *time.Time `json:"last_watched,omitempty"`
}

type nextEpisodeView struct {
	VideoID string `json:"video_id"`
	Season  int    `json:"season"`
	Number  int    `json:"number"`
	Title   string `json:"title,omitempty"`
}

func seriesCardOf(t *catalog.Title, wt *watching) seriesCard {
	c := seriesCard{Title: summary(t, wt), Episodes: len(t.Episodes), Status: seriesNotStarted}
	seasons := map[int]bool{}
	for _, e := range t.Episodes {
		seasons[e.Season] = true
		p, ok := wt.byVideo[e.ID]
		if !ok {
			continue
		}
		if p.Watched {
			c.Watched++
		}
		if c.LastWatched == nil || p.UpdatedAt.After(*c.LastWatched) {
			at := p.UpdatedAt
			c.LastWatched = &at
		}
	}
	c.Seasons = len(seasons)
	if c.LastWatched != nil {
		c.Status = seriesWatching
	}
	next, ok := nextEpisode(t, wt)
	switch {
	case ok:
		c.Next = &nextEpisodeView{VideoID: next.ID, Season: next.Season, Number: next.Number, Title: next.Title}
	case c.Episodes > 0 && c.LastWatched != nil:
		c.Status = seriesFinished
	}
	return c
}

// getSeries lists every series with the profile's progress: the ones it
// is watching first, the latest first; then the rest, most recently added
// first. The page filters and sorts them again as asked.
func (s *Server) getSeries(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	wt, _, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := []seriesCard{}
	for _, t := range lib.order {
		if t.Kind == catalog.KindSeries {
			out = append(out, seriesCardOf(t, wt))
		}
	}
	watching := func(c seriesCard) int {
		if c.Status == seriesWatching {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b seriesCard) int {
		if r := cmp.Compare(watching(a), watching(b)); r != 0 {
			return r
		}
		if watching(a) == 0 {
			return b.LastWatched.Compare(*a.LastWatched)
		}
		return b.Title.AddedAt.Compare(a.Title.AddedAt)
	})
	writeJSON(w, http.StatusOK, struct {
		Series []seriesCard `json:"series"`
	}{out})
}
