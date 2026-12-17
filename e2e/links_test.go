package e2e

import (
	"net/http"
	"slices"
	"testing"
)

type linksJSON struct {
	Journeys []struct {
		ID string `json:"id"`
	} `json:"journeys"`
	Shelves []shelfCardJSON `json:"shelves"`
}

// TestLinks: a title and a person lead to their journeys and shelves, and
// a person's journey and shelf lead to the person and to each other.
// Heat is on Michael Mann's journey and shelf; Mann has both. An actor
// and their shelf lead to each other too (Al Pacino).
func TestLinks(t *testing.T) {
	e := shelvesEnv(t)
	e.shelves()
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s := e.serve()
	dana := s.newProfile("Dana")

	const mann = "director-nm0000520" // the journey's id and the shelf's
	var heat, person linksJSON
	s.get("/api/titles/tt0113277/links", dana, http.StatusOK, &heat)
	if len(heat.Journeys) == 0 || heat.Journeys[0].ID != mann || len(heat.Shelves) != 3 || !slices.ContainsFunc(heat.Shelves, func(c shelfCardJSON) bool { return c.ID == mann }) {
		t.Errorf("Heat's links: %+v", heat) // its actors' journeys come after Mann's
	}
	s.get("/api/people/nm0000520/links", dana, http.StatusOK, &person)
	if len(person.Journeys) != 1 || person.Journeys[0].ID != mann || len(person.Shelves) != 1 || person.Shelves[0].ID != mann {
		t.Errorf("Mann's links: %+v", person)
	}
	const pacino = "actor-nm0000199"
	s.get("/api/people/nm0000199/links", dana, http.StatusOK, &person)
	if len(person.Shelves) != 1 || person.Shelves[0].ID != pacino {
		t.Errorf("Pacino's links: %+v", person)
	}
	var none linksJSON
	s.get("/api/people/nm9999999/links", dana, http.StatusOK, &none)
	if none.Journeys == nil || none.Shelves == nil || len(none.Journeys)+len(none.Shelves) != 0 {
		t.Errorf("nobody's links: %+v", none)
	}

	b := s.browser(desktop)
	b.as("Dana")
	// A title: its journeys beside it, its shelves above the cast.
	b.open("/title/tt0113277")
	b.wait(`!!document.querySelector('[data-journey-panel] [data-journey="` + mann + `"]') && !!document.querySelector('[data-links] [data-shelf="` + mann + `"]')`)
	b.eval(`!document.querySelector('[data-links] [data-journey]')`)
	b.see("Title 2 of 3")
	b.see("On these shelves")
	b.shot("title")
	b.eval(`(document.querySelector('[data-links]').scrollIntoView({block: "center"}), true)`)
	b.shot("title-shelves")
	b.click(`[data-links] [data-shelf="` + mann + `"]`)
	b.wait(`location.pathname === "/shelf/` + mann + `"`)
	b.wait(`!!document.querySelector('[data-links] [data-journey="` + mann + `"]') && !document.querySelector('[data-links] [data-shelf]')`)
	b.click(`[data-links] [data-journey="` + mann + `"]`)
	b.wait(`location.pathname === "/journey/` + mann + `"`)
	b.wait(`!!document.querySelector('[data-links] [data-shelf="` + mann + `"]')`)
	b.see("All about Michael Mann")
	b.click(`[data-person-link]`)
	b.wait(`location.pathname === "/person/nm0000520"`)
	// The person's journey and shelf under their name; Start plays the first film.
	b.wait(`!!document.querySelector('[data-paths] [data-journey="` + mann + `"]') && !!document.querySelector('[data-paths] [data-shelf="` + mann + `"]')`)
	b.see("3 titles directed by Michael Mann")
	b.shot("person")
	b.click(`[data-paths] [data-journey="` + mann + `"] button`)
	b.wait(`location.pathname.startsWith("/watch/")`)

	// An actor's page leads to their shelf, and the shelf back to them.
	b.open("/person/nm0000199")
	b.click(`[data-paths] [data-shelf="` + pacino + `"]`)
	b.wait(`location.pathname === "/shelf/` + pacino + `"`)
	b.see("Films starring Al Pacino")
	b.see("All about Al Pacino")
	b.click(`[data-person-link]`)
	b.wait(`location.pathname === "/person/nm0000199"`)
}
