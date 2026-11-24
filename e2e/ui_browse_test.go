package e2e

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestUIPersonCompany(t *testing.T) {
	s := libraryEnv(t).serve()
	b := s.browser(desktop)
	b.as("Guest")

	b.open("/person/nm0000134")
	for _, text := range []string{"Robert De Niro", "ACTOR", "American actor, director and producer", "In your library · 1", "Heat", "Neil McCauley"} {
		b.see(text)
	}
	b.wait(`[...document.querySelectorAll('img')].some(i => i.src.includes('/img/person/nm0000134/') && i.naturalWidth > 0)`)

	// Several roles: filter by one.
	b.open("/person/nm0000520")
	b.see("Michael Mann")
	b.see("DIRECTOR · WRITER · PRODUCER")
	b.see("Director · Writer · Producer") // Heat's card lists every role
	b.clickText("Producer")
	b.wait(`location.search === "?role=producer"`)
	b.see("In your library · 1")

	b.open("/company/tmdb-508")
	b.see("COMPANY")
	b.see("Regency Enterprises")
	b.see("Heat")
	b.allowError("status of 404")
	b.open("/company/tmdb-999999")
	b.see("This company is not in the library.")
}

func TestUISearch(t *testing.T) {
	s := libraryEnv(t).serve()
	b := s.browser(desktop)
	b.as("Guest")
	b.typeInto(`input[type=search][aria-label=Search]`, "Pacino")
	b.wait(`location.pathname === "/search" && location.search === "?q=Pacino"`)
	b.see("Results for “Pacino”")
	b.see("People")
	b.clickText("Al Pacino")
	b.wait(`location.pathname === "/person/nm0000199"`)

	b.open("/search?q=heat")
	b.see("Titles")
	b.wait(`!!document.querySelector('a[href="/title/tt0113277"]')`)
	b.open("/search?q=zzqqxx")
	b.see("Nothing in the library matches")
}

func TestUIBrowse(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	if code := s.do(http.MethodPut, "/api/progress/tt0113277", dana, map[string]int64{"position_ms": 500, "duration_ms": 2000}, nil); code != http.StatusOK {
		t.Fatalf("progress: %d", code)
	}
	b := s.browser(desktop)
	b.as("Dana")
	cards := func(n int) {
		b.t.Helper()
		b.wait(`!document.querySelector('[aria-busy=true]') && document.querySelectorAll('.results .card').length === ` + itoa(n))
	}

	// The header has Browse, not Movies and Series.
	b.wait(`!!document.querySelector('header nav a[href="/browse"]') && !document.querySelector('header nav a[href*="kind="]')`)
	b.open("/browse?kind=series")
	cards(1)
	b.see("Breaking Bad")

	b.open("/browse")
	b.see("Everything")
	b.see("2 titles")
	cards(2)

	// Type, then a genre.
	b.click(`label:has(input[name=kind]):nth-of-type(2)`) // "Movies"
	b.wait(`location.search === "?kind=movie"`)
	cards(1)
	b.clickText("Action")
	b.wait(`location.search === "?kind=movie&genre=action"`)
	b.see("Movies · Action")
	cards(1)
	b.clickText("Clear all")
	b.wait(`location.search === ""`)
	cards(2)

	// By decade.
	b.clickText("Year")
	b.clickText("1990s")
	b.wait(`location.search === "?decade=1990"`)
	b.see("1990s")
	cards(1)

	// By person, found by name.
	b.open("/browse")
	b.clickText("Actor or crew")
	b.typeInto(`.find input`, "De Niro")
	b.clickText("Robert De Niro")
	b.wait(`location.search.includes("person=nm0000134")`)
	b.see("with Robert De Niro")
	cards(1)
	b.click(`button[aria-label="Remove filter: Robert De Niro"]`)
	cards(2)

	// Status and subtitle language.
	b.open("/browse?status=in-progress")
	cards(1)
	b.see("Heat")
	b.open("/browse?status=watched")
	b.see("Nothing matches these filters.")
	b.open("/browse")
	b.see("Has subtitles in")
	b.see("Hebrew")
	b.open("/browse?sublang=he&sort=-year")
	cards(2)
	b.wait(`document.querySelector('.results .card .name')?.textContent === "Breaking Bad"`) // 2008 before 1995
}

func TestUIHistory(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	s.do(http.MethodPut, "/api/progress/tt0903747-s01e04", dana, map[string]int64{"position_ms": 500, "duration_ms": 2000}, nil)
	b := s.browser(desktop)
	b.as("Dana")
	b.clickText("History")
	b.wait(`location.pathname === "/history"`)
	b.see("Breaking Bad")
	b.see("S1 E4: Cancer Man")
	// A poster opens the title's page (at the episode's season), never the player.
	b.wait(`!!document.querySelector('main a[href="/title/tt0903747?season=1"]') && !document.querySelector('main a[href^="/watch/"]')`)
	b.click(`main ol a`)
	b.wait(`location.pathname === "/title/tt0903747" && location.search === "?season=1"`)

	b.as("Guest")
	b.open("/history")
	b.see("Guest keeps no history.")
}

func itoa(n int) string { return strconv.Itoa(n) }

// TestUIPeople: the people browser lists everyone in a role, by name, with
// photos and a bar of letters that jumps; Movies and Series are not in the
// header, People is.
func TestUIPeople(t *testing.T) {
	s := libraryEnv(t).serve()
	type card struct {
		ID     string            `json:"id"`
		Name   string            `json:"name"`
		Photo  map[string]string `json:"photo"`
		Titles int               `json:"titles"`
	}
	var actors, directors struct {
		Role   string `json:"role"`
		People []card `json:"people"`
	}
	s.get("/api/people", guest, http.StatusOK, &actors)
	s.get("/api/people?role=director", guest, http.StatusOK, &directors)
	var names []string
	for _, p := range actors.People {
		names = append(names, p.Name)
	}
	if actors.Role != "actor" || strings.Join(names, ", ") != "Aaron Paul, Al Pacino, Bryan Cranston, Robert De Niro" ||
		actors.People[3].Titles != 1 || actors.People[3].Photo["200"] == "" {
		t.Errorf("actors: %+v", actors)
	}
	if len(directors.People) != 1 || directors.People[0].Name != "Michael Mann" {
		t.Errorf("directors: %+v", directors)
	}
	s.get("/api/people?role=grip", guest, http.StatusBadRequest, nil)

	b := s.browser(desktop)
	b.as("Guest")
	b.click(`header nav a[href="/people"]`)
	b.see("Robert De Niro")
	b.wait(`document.querySelectorAll('.person').length === 4 && !!document.querySelector('.person img')`)
	// The letters: A, B and R have people, others are greyed out.
	b.wait(`!document.querySelector('button[aria-label="Jump to R"]').disabled && document.querySelector('button[aria-label="Jump to C"]').disabled`)
	b.eval(`(document.querySelector(".page").style.paddingBottom = "3000px") === "3000px"`) // room to scroll: the library is small
	b.click(`button[aria-label="Jump to R"]`)
	b.wait(`Math.abs(document.getElementById("letter-R").getBoundingClientRect().top - 64) < 40`)
	// Directors.
	b.click(`a[href="/people?role=director"]`)
	b.see("Michael Mann")
	b.wait(`document.querySelectorAll('.person').length === 1`)
	b.noHorizontalScroll()
}
