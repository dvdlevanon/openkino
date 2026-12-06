package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// The profile's Watch later list: movies and series it means to watch. A
// title leaves once the profile has watched it all (a movie to its end, a
// series every episode), or when taken off. The guest keeps none.

// laterLimit is how many titles home's Watch later row shows; the page
// shows them all.
const laterLimit = 24

// laterTitle finds a movie or a series for the list; an episode is not one.
func (s *Server) laterTitle(w http.ResponseWriter, r *http.Request) (*catalog.Title, bool) {
	lib, ok := s.lib(w, r)
	if !ok {
		return nil, false
	}
	id := r.PathValue("id")
	t, ok := lib.titles[id]
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no title %q", id))
		return nil, false
	}
	return t, true
}

// putLater puts a title on the profile's list. One already watched in full
// is put on too: watching it again is a reason.
func (s *Server) putLater(w http.ResponseWriter, r *http.Request) {
	t, ok := s.laterTitle(w, r)
	if !ok {
		return
	}
	if p := profileOf(r); p.KeepHistory {
		if err := s.State.AddLater(r.Context(), p.ID, t.ID); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Later bool `json:"later"`
	}{true})
}

// deleteLater takes a title off the profile's list.
func (s *Server) deleteLater(w http.ResponseWriter, r *http.Request) {
	t, ok := s.laterTitle(w, r)
	if !ok {
		return
	}
	if p := profileOf(r); p.KeepHistory {
		if err := s.State.RemoveLater(r.Context(), p.ID, t.ID); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// getLater is the profile's list, the latest added first: the titles in
// the library that its lists show.
func (s *Server) getLater(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	wt, _, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, laterOf(lib, wt, 0))
}

// laterOf is the profile's list as summaries, up to limit (0: all).
func laterOf(lib *library, wt *watching, limit int) []titleSummary {
	out := []titleSummary{}
	for _, id := range wt.laterIDs {
		t, ok := lib.titles[id]
		if !ok || lib.hidden[id] {
			continue
		}
		if limit > 0 && len(out) == limit {
			break
		}
		out = append(out, summary(t, wt))
	}
	return out
}

// watchedOff takes a title off the profile's list once it has watched
// every video of it. Called when a video becomes watched; a failure is
// logged, not answered: the watch itself was saved.
func (s *Server) watchedOff(ctx context.Context, p state.Profile, t *catalog.Title) {
	wt, _, err := s.watchingOf(ctx, p)
	if err == nil && wt.later[t.ID] && wt.titleWatched(t) {
		err = s.State.RemoveLater(ctx, p.ID, t.ID)
	}
	if err != nil {
		slog.Warn("watch later: take a watched title off", "profile", p.ID, "title", t.ID, "err", err)
	}
}
