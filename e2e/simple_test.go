package e2e

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/state"
	statesqlite "github.com/dvdlevanon/openkino/internal/store/state/sqlite"
)

type simpleJSON struct {
	Big *struct {
		ID string `json:"id"`
	} `json:"big"`
	Continue []struct {
		VideoID string `json:"video_id"`
	} `json:"continue"`
	Rows []struct {
		Theme string        `json:"theme"`
		Name  string        `json:"name"`
		Line  string        `json:"line"`
		Items []summaryJSON `json:"items"`
	} `json:"rows"`
}

// TestAPISimple: simple mode's home has the programme's rows, planned by
// the server itself when there is none; a title "not for us" leaves at
// once and never returns, until it is let back in.
func TestAPISimple(t *testing.T) {
	e := newEnv(t)
	fillCatalog(t, e, 0, 400)
	s := e.serve()
	dana := s.newProfile("Dana")

	var home simpleJSON
	s.get("/api/simple", dana, http.StatusOK, &home)
	if len(home.Rows) != 6 {
		t.Fatalf("%d rows", len(home.Rows))
	}
	for _, r := range home.Rows {
		if r.Name == "" || r.Line == "" || len(r.Items) < 6 {
			t.Errorf("row %+v", r)
		}
	}
	var again simpleJSON
	s.get("/api/simple", dana, http.StatusOK, &again)
	if again.Rows[0].Theme != home.Rows[0].Theme || !slices.Equal(ids(again.Rows[0].Items), ids(home.Rows[0].Items)) {
		t.Error("the rows changed by opening the page")
	}

	id := home.Rows[0].Items[0].ID
	offered := func() bool {
		var h simpleJSON
		s.get("/api/simple", dana, http.StatusOK, &h)
		return slices.ContainsFunc(h.Rows, func(r struct {
			Theme string        `json:"theme"`
			Name  string        `json:"name"`
			Line  string        `json:"line"`
			Items []summaryJSON `json:"items"`
		}) bool {
			return slices.Contains(ids(r.Items), id)
		})
	}
	var title struct {
		NotForUs bool `json:"not_for_us"`
	}
	if code := s.do(http.MethodPut, "/api/not-for-us/"+id, dana, nil, nil); code != http.StatusNoContent || offered() {
		t.Errorf("not for us: %d, offered %v", code, offered())
	}
	s.get("/api/titles/"+id, dana, http.StatusOK, &title)
	if !title.NotForUs {
		t.Error("its page does not say so")
	}
	if r := e.Run("programme", "--weeks", "104", "--dry-run", "--json"); r.Code != 0 || slices.Contains(comingIDs(t, r.Stdout), id) {
		t.Errorf("it is planned again: exit %d %s", r.Code, r.Stderr)
	}
	if code := s.do(http.MethodDelete, "/api/not-for-us/"+id, dana, nil, nil); code != http.StatusNoContent || !offered() {
		t.Errorf("let back in: %d, offered %v", code, offered())
	}
	if code := s.do(http.MethodPut, "/api/not-for-us/tt0000001", dana, nil, nil); code != http.StatusNotFound {
		t.Errorf("no such title: %d", code)
	}

	// Already watched: it leaves this profile's rows, not another's.
	if code := s.do(http.MethodPut, "/api/watched/"+id, dana, map[string]bool{"watched": true}, nil); code != http.StatusOK || offered() {
		t.Errorf("watched: %d, offered %v", code, offered())
	}
	home = simpleJSON{}
	s.get("/api/simple", s.newProfile("Noa"), http.StatusOK, &home)
	if !slices.Contains(ids(home.Rows[0].Items), id) {
		t.Error("it left another profile's rows")
	}

	mode := "/api/profiles/" + strconv.FormatInt(dana, 10) + "/mode"
	if code := s.do(http.MethodPut, mode, 0, map[string]string{"mode": "expert"}, nil); code != http.StatusBadRequest {
		t.Errorf("no such mode: %d", code)
	}
}

// TestUISimple: a new profile opens in simple mode: a few rows and no
// sections; it plays from there, finds a title by search, says "Not for
// us", switches to everything and back. In Hebrew and on a phone too.
func TestUISimple(t *testing.T) {
	e := libraryEnv(t)
	e.WriteConfig(strings.Replace(e.Config(), "metadata: [en]", "metadata: [en]\n  ui: [en, he]", 1))
	// The library is too small for a programme: one written by hand.
	st, err := statesqlite.Open(t.Context(), e.Path("db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	err = st.PlanProgramme(t.Context(), time.Time{}, []state.ProgrammeRow{{From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Theme: "heist",
		Name: map[string]string{"en": "The perfect plan"}, Line: map[string]string{"en": "It never is."}, Titles: []string{"tt0113277", "tt0903747"}}})
	if err = errors.Join(err, st.Close()); err != nil {
		t.Fatal(err)
	}
	s := e.serve()
	s.newProfile("Dana")
	b := s.browser(desktop)
	b.asIs("Dana")
	b.see("The perfect plan")
	b.wait(`!!document.querySelector("[data-big]") && !document.querySelector("nav.sections") && !document.querySelector("header .queue")`)
	b.shot("home")

	// The languages and the look are here too.
	b.wait(`!!document.querySelector("header .langs .lang")`)
	b.click(`header button[aria-label="Look: size, theme and keyboard"]`)
	b.click(`[data-theme-pick=forest]`)
	b.wait(`document.documentElement.dataset.theme === "forest"`)
	b.open("/")
	b.click(`header .langs .lang`)
	b.click(`[data-ui=he]`)
	b.wait(`document.documentElement.dir === "rtl"`)
	b.click(`header .langs .lang`)
	b.click(`[data-ui=en]`)
	b.see("The perfect plan")

	// A card leads to the short page, which plays.
	b.click(`#main .row a[href="/title/tt0113277"]`)
	b.see("Obsessive master thief")
	b.wait(`!document.querySelector(".geek") && !document.querySelector("[data-later]")`)
	b.shot("movie")
	b.click(`a[data-play]`)
	b.wait(`location.pathname === "/watch/tt0113277" && !!document.querySelector(".player video")`)

	// A series: its episodes.
	b.open("/title/tt0903747")
	b.see("Cancer Man")
	b.shot("series")

	// Search reaches the whole library.
	b.typeInto(`header input[type=search]`, "heat")
	b.wait(`location.pathname === "/search" && !!document.querySelector("#main a[href='/title/tt0113277']")`)

	// Not for us: gone from home, and back.
	b.open("/title/tt0113277")
	b.click(`[data-not-for-us=in]`)
	b.see("We won't suggest it again.")
	b.open("/")
	b.see("The perfect plan")
	b.wait(`!document.querySelector("#main a[href='/title/tt0113277']")`)
	b.open("/title/tt0113277")
	b.click(`[data-not-for-us=out]`)
	b.wait(`!!document.querySelector("[data-not-for-us=in]")`)

	// Already watched: a movie, and a series whole; both leave home.
	for _, id := range []string{"tt0113277", "tt0903747"} {
		b.open("/title/" + id)
		b.click(`[data-watched][aria-pressed=false]`)
		b.wait(`!!document.querySelector("[data-watched][aria-pressed=true]")`)
	}
	b.shot("watched")
	b.open("/")
	b.see("Nothing to show here yet.")
	for _, id := range []string{"tt0113277", "tt0903747"} {
		b.open("/title/" + id)
		b.click(`[data-watched][aria-pressed=true]`)
		b.wait(`!!document.querySelector("[data-watched][aria-pressed=false]")`)
	}

	// Everything, and back, remembered by the profile.
	b.open("/")
	b.click(`header [data-mode=simple]`)
	b.wait(`!!document.querySelector("nav.sections") && !!document.querySelector("header .shuffle")`)
	b.see("Can't decide?")
	b.open("/browse")
	b.click(`header [data-mode=advanced]`)
	b.wait(`location.pathname === "/" && !document.querySelector("nav.sections")`)
	b.see("The perfect plan")

	pb := s.browser(phone)
	pb.asIs("Dana")
	pb.see("The perfect plan")
	pb.wait(`!document.querySelector(".tabbar")`)
	for _, p := range []string{"/", "/title/tt0113277", "/title/tt0903747"} {
		pb.open(p)
		pb.wait(`!!document.querySelector("#main h1") && !document.querySelector('[aria-busy=true]')`)
		pb.noHorizontalScroll()
		pb.wait(`[...document.querySelectorAll('header a, header button')].filter(e => e.offsetParent !== null)
			.every(e => e.getBoundingClientRect().height >= 44 && e.getBoundingClientRect().width >= 44)`)
	}
	pb.shot("phone-title")
	pb.click(`header .logo`) // the way home: there is no tab bar
	pb.wait(`location.pathname === "/"`)
	pb.see("The perfect plan")
	pb.shot("phone")
}
