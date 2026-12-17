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
	b.see("Movies and series")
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
	b.wait(`!!document.querySelector('nav.sections a[href="/browse"]') && !document.querySelector('nav.sections a[href*="kind="]')`)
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
	b.wait(`location.search === "?kind=movie&f=genre%3Aaction"`)
	b.see("Movies · Action")
	cards(1)
	b.clickText("Clear all")
	b.wait(`location.search === ""`)
	cards(2)

	// By decade; home's older links still work.
	b.click(`.by [role=tab]:nth-of-type(2)`) // "Year"
	b.clickText("1990s")
	b.wait(`location.search === "?f=decade%3A1990"`)
	b.see("1990s")
	cards(1)
	b.open("/browse?genre=action") // from home: the results first, the genres closed
	cards(1)
	b.see("Heat")
	b.wait(`!document.querySelector('.by [aria-selected=true]')`)

	// By person, picked from the photos.
	b.open("/browse")
	b.clickText("Actor or crew")
	b.typeInto(`.picker input`, "De Niro")
	b.click(`[data-pick="nm0000134"]`)
	b.wait(`location.search === "?f=person%3Anm0000134"`)
	b.see("Robert De Niro")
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

// TestUIBrowsePages: Next and Previous go to the other page of results
// from its top, not where the buttons were (here a page is one title: the
// page asks for page_size=1, and is made tall).
func TestUIBrowsePages(t *testing.T) {
	s := libraryEnv(t).serve()
	s.newProfile("Dana")
	b := s.browser(desktop)
	b.as("Dana")
	b.open("/browse?sort=-year")
	b.wait(`document.querySelectorAll('.results .card').length === 2`)
	b.eval(`(() => {
		const f = window.fetch;
		window.fetch = (u, o) => f(String(u).startsWith('/api/titles?') ? u + '&page_size=1' : u, o);
		document.body.style.minHeight = '4000px';
		return true;
	})()`)
	b.click(`nav.sections a[href="/browse"]`)
	b.wait(`document.querySelectorAll('.results .card').length === 1 && !!document.querySelector('.pager')`)
	for _, step := range []struct{ button, search string }{{"Next", "?page=2"}, {"Previous", ""}} {
		b.eval(`(window.scrollTo(0, document.documentElement.scrollHeight), window.scrollY > 500)`)
		b.clickText(step.button)
		b.wait(`location.search === "` + step.search + `" && window.scrollY === 0`)
	}
}

func TestUIHistory(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	s.do(http.MethodPut, "/api/progress/tt0903747-s01e04", dana, map[string]int64{"position_ms": 500, "duration_ms": 2000}, nil)
	b := s.browser(desktop)
	b.as("Dana")
	b.click(`header a[href="/history"]`) // an icon beside the profile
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
	b.click(`nav.sections a[href="/people"]`)
	b.see("Robert De Niro")
	b.wait(`document.querySelectorAll('.person').length === 4 && !!document.querySelector('.person img')`)
	// The letters: A, B and R have people, others are greyed out.
	b.wait(`!document.querySelector('button[aria-label="Jump to R"]').disabled && document.querySelector('button[aria-label="Jump to C"]').disabled`)
	b.eval(`(document.querySelector(".page").style.paddingBottom = "3000px") === "3000px"`) // room to scroll: the library is small
	b.click(`button[aria-label="Jump to R"]`)
	// Just under the top bar and the sticky letters.
	b.wait(`Math.abs(document.getElementById("letter-R").getBoundingClientRect().top - document.querySelector("header").getBoundingClientRect().bottom - 64) < 40`)
	// Directors.
	b.click(`a[href="/people?role=director"]`)
	b.see("Michael Mann")
	b.wait(`document.querySelectorAll('.person').length === 1`)
	b.noHorizontalScroll()
}

// TestUIBrowseConditions: conditions from every tab, joined by AND or OR
// with one click, each turned off and on, removed; the pickers keep their
// place while picking; a new load keeps it all.
func TestUIBrowseConditions(t *testing.T) {
	s := libraryEnv(t).serve()
	b := s.browser(desktop)
	b.as("Guest")
	b.open("/browse")
	cards := func(n int) {
		b.t.Helper()
		b.wait(`document.querySelector('.results')?.getAttribute('aria-busy') === 'false' && document.querySelectorAll('.results .card').length === ` + itoa(n))
	}
	cards(2)

	// Crime AND the 1990s AND Al Pacino: Heat.
	b.clickText("Crime")
	b.click(`.by [role=tab]:nth-of-type(2)`)
	b.clickText("1990s")
	b.clickText("Actor or crew")
	b.wait(`!!document.querySelector('[data-pick="nm0000199"]')`)
	b.eval(`(document.querySelector('.picker .box').scrollTop = 0, true)`)
	b.click(`[data-pick="nm0000199"]`)
	b.wait(`location.search === "?f=genre%3Acrime&f=decade%3A1990&f=person%3Anm0000199"`)
	cards(1)
	b.see("Crime and 1990s and Al Pacino")
	b.wait(`document.querySelector('.active .total')?.textContent === "1 title"`)
	// The picker stayed (not drawn again): Pacino is ticked in place.
	b.wait(`document.querySelector('[data-pick="nm0000199"]').getAttribute('aria-pressed') === 'true'`)
	b.shot("and")

	// Bryan Cranston too: nobody is in both with AND; OR finds both.
	b.typeInto(`.picker input`, "Cranston")
	b.click(`[data-pick="nm0186505"]`)
	cards(0)
	b.see("Nothing matches these filters.")
	b.click(`.join`) // the AND between two conditions flips them all to OR
	b.wait(`location.search.endsWith("&match=any")`)
	cards(2)
	b.see("Crime or 1990s or Al Pacino or Bryan Cranston")
	b.wait(`[...document.querySelectorAll('.join')].every(j => j.textContent.trim() === "or")`)
	b.shot("or")
	b.click(`[data-match="all"]`)
	cards(0)

	// Cranston off (kept, crossed out): Heat again; on: nothing.
	b.click(`[data-cond="person:nm0186505"] .toggle`)
	b.wait(`location.search.includes("off=person%3Anm0186505")`)
	b.wait(`document.querySelector('[data-cond="person:nm0186505"]').classList.contains('off')`)
	cards(1)
	b.open(evalAs[string](b, `location.pathname + location.search`)) // a new load keeps it
	cards(1)
	b.wait(`document.querySelector('[data-cond="person:nm0186505"] .toggle').getAttribute('aria-checked') === 'false'`)
	b.see("Bryan Cranston")
	b.click(`[data-cond="person:nm0186505"] .toggle`)
	cards(0)
	b.click(`button[aria-label="Remove filter: Bryan Cranston"]`)
	cards(1)

	// A company, picked from the logos; with the series type nothing is left.
	b.clickText("Company")
	b.wait(`!!document.querySelector('[data-pick="tmdb-508"]')`)
	b.click(`[data-pick="tmdb-508"]`)
	b.wait(`location.search.includes("f=company%3Atmdb-508")`)
	cards(1)
	b.click(`label:has(input[name=kind]):nth-of-type(3)`) // "Series"
	cards(0)
	b.shot("company")
	b.clickText("Clear all")
	cards(2)

	// The phone: the same conditions, nothing sideways.
	pb := s.browser(phone)
	pb.as("Guest")
	pb.open("/browse?f=genre%3Acrime&f=person%3Anm0000134&off=decade%3A2000&match=any")
	pb.wait(`document.querySelectorAll('.cond').length === 3 && document.querySelector('.results')?.getAttribute('aria-busy') === 'false'`)
	pb.noHorizontalScroll()
	pb.click(`.by [role=tab]:nth-of-type(3)`) // "Actor or crew"
	pb.wait(`!!document.querySelector('[data-pick="nm0000134"][aria-pressed=true]')`)
	pb.noHorizontalScroll()
	pb.shot("phone")
}

// Ratings: the movie page's ten stars, the episode's compact one, History,
// the end of playback, Browse's filter and sort; none for the guest.
func TestUIRatings(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	s.do(http.MethodPut, "/api/watched/tt0903747-s01e04", dana, map[string]bool{"watched": true}, nil)
	b := s.browser(desktop)
	b.as("Dana")

	// The movie page: hover shows, a click rates.
	b.open("/title/tt0113277")
	b.wait(`!!document.querySelector('[data-rate="tt0113277"] [data-star="8"]')`)
	b.see("Rate it")
	b.click(`[data-rate="tt0113277"] [data-star="8"]`)
	b.wait(`document.querySelector('[data-rate="tt0113277"]').dataset.mine === "8"`)
	b.see("8/10")
	var tv titleJSON
	s.get("/api/titles/tt0113277", dana, 200, &tv)
	if tv.MyRating != 8 {
		t.Errorf("saved: %d", tv.MyRating)
	}
	// A click on the rating it has takes it back; then 9.
	b.click(`[data-rate="tt0113277"] [data-star="8"]`)
	b.wait(`document.querySelector('[data-rate="tt0113277"]').dataset.mine === "0"`)
	b.click(`[data-rate="tt0113277"] [data-star="9"]`)
	b.wait(`document.querySelector('[data-rate="tt0113277"]').dataset.mine === "9"`)
	b.shot("movie")

	// The episode, on the series page: a small button opens the stars.
	b.open("/title/tt0903747?season=1")
	b.click(`[data-rate="tt0903747-s01e04"] .chip`)
	b.click(`[data-rate="tt0903747-s01e04"] [data-star="7"]`)
	b.wait(`document.querySelector('[data-rate="tt0903747-s01e04"] .chip b')?.textContent === "7"`)
	b.shot("episode")

	// History shows it, and rates there too.
	b.open("/history")
	b.wait(`document.querySelector('main li [data-rate="tt0903747-s01e04"] .chip b')?.textContent === "7"`)
	b.shot("history")

	// Browse: at least 9, then by rating.
	b.open("/browse")
	b.see("My rating")
	b.click(`[data-filter=rating] input[value="9"]`)
	b.wait(`location.search === "?rating=9" && document.querySelectorAll('.results .card').length === 1`)
	b.see("★ 9/10")
	b.shot("browse")
	b.click(`[data-filter=rating] input[value="none"]`)
	b.wait(`location.search === "?rating=none" && !document.querySelector('[aria-busy=true]') && document.querySelectorAll('.results .card').length === 1 && document.querySelector('.results .card .name').textContent === "Breaking Bad"`)

	// The end of the movie asks how it was.
	b.open("/watch/tt0113277")
	b.wait(`!!document.querySelector('video') && document.querySelector('video').readyState >= 1`)
	b.eval(`(() => { document.querySelector('video').dispatchEvent(new Event('ended')); return true })()`)
	b.see("How was it?")
	b.shot("end")
	b.click(`[data-how] [data-star="10"]`)
	b.wait(`document.querySelector('[data-how] [data-rate]').dataset.mine === "10"`)
	s.get("/api/titles/tt0113277", dana, 200, &tv)
	if tv.MyRating != 10 {
		t.Errorf("after the end: %d", tv.MyRating)
	}

	// The guest rates nothing.
	b.as("Guest")
	b.open("/title/tt0113277")
	b.see("Heat")
	b.wait(`!document.querySelector('[data-rate]')`)
	b.open("/browse")
	b.see("2 titles")
	b.wait(`!document.querySelector('[data-filter=rating]')`)
}
