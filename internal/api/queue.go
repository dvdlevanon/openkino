package api

import (
	"errors"
	"net/http"

	"github.com/dvdlevanon/openkino/internal/ingest"
)

// queueItem is a library video waiting for its encode.
type queueItem struct {
	ingest.QueuedVideo
	Poster imageView `json:"poster,omitempty"`
	Kind   string    `json:"kind"` // movie or series: what TitleID is
}

// queueView is the encode queue, in the order encode.sh takes it.
type queueView struct {
	Items   []queueItem   `json:"items"`
	Running *queueRunning `json:"running,omitempty"` // the encode running now, if any
}

type queueRunning struct {
	VideoID string  `json:"video_id"`
	Percent float64 `json:"percent"`
	ETAMS   int64   `json:"eta_ms,omitempty"`
}

// getEncodeQueue lists the videos waiting for their encode.
func (s *Server) getEncodeQueue(w http.ResponseWriter, r *http.Request) {
	q, err := s.Ingest.EncodeQueue(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	lib, _ := s.catalog.get(r.Context()) // pictures only: the queue works without the catalog
	if lib != nil {
		lib = lib.localized(s.langsFor(r))
	}
	out := queueView{Items: make([]queueItem, 0, len(q))}
	for _, v := range q {
		it := queueItem{QueuedVideo: v, Kind: "movie"}
		if lib != nil {
			if t, ok := lib.titles[v.TitleID]; ok {
				sum := summary(t, nil)
				it.Poster, it.Kind = sum.Poster, sum.Kind
			}
		}
		out.Items = append(out.Items, it)
	}
	if p, ok := s.Ingest.EncodeRunning(); ok {
		run := &queueRunning{VideoID: p.Item, Percent: p.Percent()}
		if eta, ok := p.ETA(); ok {
			run.ETAMS = eta.Milliseconds()
		}
		out.Running = run
	}
	writeJSON(w, http.StatusOK, out)
}

// putEncodeQueue saves the order people gave the queue.
func (s *Server) putEncodeQueue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		VideoIDs []string `json:"video_ids"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.Ingest.SetEncodeOrder(r.Context(), in.VideoIDs); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, ingest.ErrNotQueued) {
			status = http.StatusBadRequest
		}
		writeError(w, status, err)
		return
	}
	s.events().Info("encode order changed", "first", in.VideoIDs)
	s.getEncodeQueue(w, r)
}
