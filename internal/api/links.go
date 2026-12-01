package api

import (
	"net/http"
	"slices"

	"github.com/dvdlevanon/openkino/internal/brain/shelf"
)

// linksView is where a title or a person leads: the journeys and shelves
// that hold the title, or that are the person's.
type linksView struct {
	Journeys []journeyCard `json:"journeys"`
	Shelves  []shelfCard   `json:"shelves"`
}

// getTitleLinks: the journeys and shelves a title is on.
func (s *Server) getTitleLinks(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.links(w, r,
		func(j []string, _ map[string]string) bool { return slices.Contains(j, id) },
		func(sh shelf.Shelf) bool {
			return slices.ContainsFunc(sh.Items, func(it shelf.Item) bool { return it.Owned && it.TitleID == id })
		})
}

// getPersonLinks: the person's journeys and shelves.
func (s *Server) getPersonLinks(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.links(w, r,
		func(_ []string, args map[string]string) bool { return args["person_id"] == id },
		func(sh shelf.Shelf) bool { return sh.PersonID == id })
}

// links lists the journeys and shelves that pass the filters, the
// profile's journeys first and the closest shelves to complete first.
func (s *Server) links(w http.ResponseWriter, r *http.Request, journeyOK func(titles []string, args map[string]string) bool, shelfOK func(shelf.Shelf) bool) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	p := profileOf(r)
	wt, _, err := s.watchingOf(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	runs, err := s.State.JourneyRuns(r.Context(), p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	shelves, err := s.makeShelves(r, lib)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := linksView{Journeys: []journeyCard{}, Shelves: []shelfCard{}}
	for i := range lib.journeys {
		if j := &lib.journeys[i]; journeyOK(j.Titles, j.Args) {
			out.Journeys = append(out.Journeys, lib.card(j, wt, runs))
		}
	}
	ownFirst(out.Journeys)
	for _, sh := range shelves { // the maker's order: the closest to complete first
		if shelfOK(sh) {
			out.Shelves = append(out.Shelves, lib.shelfCardOf(sh, wt))
		}
	}
	writeJSON(w, http.StatusOK, out)
}
