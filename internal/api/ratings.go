package api

import (
	"fmt"
	"net/http"
)

// rateID is what a video's rating rates: its episode, else its movie.
func rateID(ref videoRef) string {
	if ref.episode != nil {
		return ref.episode.ID
	}
	return ref.title.ID
}

// ratable reports whether id is a title (a movie or a series) or an
// episode in the library.
func (l *library) ratable(id string) bool {
	if _, ok := l.titles[id]; ok {
		return true
	}
	ref, ok := l.videos[id]
	return ok && ref.episode != nil && ref.episode.ID == id
}

type ratingIn struct {
	Rating int `json:"rating"`
}

// putRating rates a movie, a series or an episode for the profile, 1 to
// 10. The guest keeps none: accepted, not saved.
func (s *Server) putRating(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !lib.ratable(id) {
		writeError(w, http.StatusNotFound, fmt.Errorf("no title or episode %q", id))
		return
	}
	var in ratingIn
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Rating < 1 || in.Rating > 10 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("rating: %d must be 1 to 10", in.Rating))
		return
	}
	if p := profileOf(r); p.KeepHistory {
		if err := s.State.SetRating(r.Context(), p.ID, id, in.Rating); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, in)
}

// deleteRating takes the profile's rating back.
func (s *Server) deleteRating(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !lib.ratable(id) {
		writeError(w, http.StatusNotFound, fmt.Errorf("no title or episode %q", id))
		return
	}
	if p := profileOf(r); p.KeepHistory {
		if err := s.State.ClearRating(r.Context(), p.ID, id); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
