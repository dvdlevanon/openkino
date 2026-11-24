package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// personCard is a person in the people browser.
type personCard struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Photo  imageView `json:"photo,omitempty"`
	Titles int       `json:"titles"` // titles in the library with them in this role
}

// browseRoles are the roles the people browser lists.
var browseRoles = []string{catalog.RoleActor, catalog.RoleDirector, catalog.RoleWriter, catalog.RoleProducer}

// getPeople lists everyone with a role in the library's titles (?role=,
// actor by default), by name, with their photo.
func (s *Server) getPeople(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	role := r.URL.Query().Get("role")
	if role == "" {
		role = catalog.RoleActor
	}
	if !slices.Contains(browseRoles, role) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("role %q: one of %s", role, strings.Join(browseRoles, ", ")))
		return
	}
	out := []personCard{}
	for id, credits := range lib.byPerson {
		titles := map[string]bool{}
		for _, c := range credits {
			if c.credit.Role == role {
				titles[c.title.ID] = true
			}
		}
		if len(titles) == 0 {
			continue
		}
		card := personCard{ID: id, Titles: len(titles), Name: credits[0].credit.Name}
		if p, ok := lib.people[id]; ok {
			card.Name, card.Photo = p.Name, picture(imgPerson, p.ID, p.Photo, "photo")
		}
		if strings.TrimSpace(card.Name) == "" {
			continue
		}
		out = append(out, card)
	}
	col := collate.New(language.Und, collate.IgnoreCase, collate.Loose)
	slices.SortFunc(out, func(a, b personCard) int {
		if c := col.CompareString(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	writeJSON(w, http.StatusOK, struct {
		Role   string       `json:"role"`
		People []personCard `json:"people"`
	}{role, out})
}
