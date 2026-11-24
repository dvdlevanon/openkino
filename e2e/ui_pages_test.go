package e2e

import (
	"net/http"
	"strings"
	"testing"
)

// as picks a profile in the browser.
func (b *browser) as(name string) {
	b.t.Helper()
	b.open("/profiles")
	b.see("Who's watching?")
	b.clickText(name)
	b.wait(`!!document.querySelector('[aria-label="Switch profile (` + name + `)"]')`)
}

// set changes a select's value as a person would.
func (b *browser) set(selector, value string) {
	b.t.Helper()
	b.eval(`(() => { const s = document.querySelector(` + jsString(selector) + `); s.value = ` + jsString(value) +
		`; s.dispatchEvent(new Event("change", { bubbles: true })); return s.value === ` + jsString(value) + ` })()`)
}

func (b *browser) eval(js string) {
	b.t.Helper()
	if !evalAs[bool](b, js) {
		b.t.Fatalf("%s: false", js)
	}
}

func jsString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}

func TestUIHome(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	if code := s.do(http.MethodPut, "/api/progress/tt0113277", dana, map[string]int64{"position_ms": 500, "duration_ms": 2000}, nil); code != http.StatusOK {
		t.Fatalf("progress: %d", code)
	}
	b := s.browser(desktop)

	// The guest has no history: a welcome, the rows, the genres.
	b.as("Guest")
	b.see("What shall we watch?")
	b.see("Recently added")
	b.see("Breaking Bad")
	// A row per genre, its heading a link to Browse.
	b.wait(`!!document.querySelector('#genre-crime a[href="/browse?genre=crime"]') && document.querySelectorAll('[aria-labelledby="genre-crime"] .card').length === 2`)
	b.wait(`[...document.querySelectorAll('img')].some(i => i.complete && i.naturalWidth > 0)`) // posters load

	// Rows scroll sideways with arrows, not a scrollbar: squeezed until it
	// overflows, the first row offers "on", then "back" once scrolled.
	b.eval(`(() => { const tr = document.querySelector(".scroller .track"); return tr.offsetHeight === tr.clientHeight })()`)
	b.eval(`(() => { const sc = [...document.querySelectorAll(".scroller")].find(s => s.querySelector(".track").children.length > 1); sc.id = "wide"; sc.style.width = "200px"; return true })()`)
	b.wait(`!!document.querySelector('#wide .arrow.next') && !document.querySelector('#wide .arrow.prev')`)
	b.eval(`(document.querySelector("#wide .arrow.next").click(), true)`)
	b.wait(`document.querySelector("#wide .track").scrollLeft > 0 && !!document.querySelector('#wide .arrow.prev')`)
	// The mouse drags it back, and the drag does not open the card under it.
	b.wait(`document.querySelector("#wide .track").scrollLeft > 100`)
	b.drag("#wide .track", 150)
	b.wait(`document.querySelector("#wide .track").scrollLeft < 20`)
	b.eval(`location.pathname === "/"`)
	b.open("/")
	b.see("Recently added")

	// A card opens the title, without reloading the app.
	b.eval(`(window.__marker = 1) === 1`)
	b.click(`a[href="/title/tt0903747"]`)
	b.see("SERIES")
	b.eval(`window.__marker === 1`)

	// Surprise me lands on a title page.
	b.open("/")
	b.clickText("Surprise me")
	b.wait(`location.pathname.startsWith("/title/")`)

	// Dana is part way through Heat: resume it from home.
	b.as("Dana")
	b.see("CONTINUE WATCHING")
	b.see("Heat")
	b.wait(`!!document.querySelector('.hero a[href="/watch/tt0113277"]')`)
	// The Resume button plays; posters only open title pages.
	b.wait(`document.querySelectorAll('a.card').length > 0 && !document.querySelector('a.card[href^="/watch/"]')`)
}

func TestUIMovie(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	b := s.browser(desktop)
	b.as("Dana")
	b.open("/title/tt0113277")
	for _, text := range []string{"Heat", "1995", "2h 50m", "Obsessive master thief", "Al Pacino", "Lt. Vincent Hanna",
		"Robert De Niro", "Michael Mann", "Director · Writer · Producer", "Warner Bros. Pictures", "Up next", "Breaking Bad",
		"More crime", "English · Stereo", "Mark as watched"} {
		b.see(text)
	}
	b.wait(`!!document.querySelector('img[alt="Regency Enterprises"]')`)
	b.wait(`!!document.querySelector('a[href="/browse?genre=crime"]')`)
	b.wait(`!!document.querySelector('a.play[href="/watch/tt0113277"]')`)

	// Subtitle language: this profile's, remembered.
	b.wait(`document.querySelector('select[name=subtitle-language]')?.value === "he"`)
	b.set(`select[name=subtitle-language]`, "en")
	b.open("/title/tt0113277")
	b.wait(`document.querySelector('select[name=subtitle-language]')?.value === "en"`)

	// Mark as watched, as Dana.
	b.clickText("Mark as watched")
	b.see("✓ Watched")
	var title struct {
		Watched bool `json:"watched"`
	}
	s.get("/api/titles/tt0113277", dana, http.StatusOK, &title)
	if !title.Watched {
		t.Error("not watched after clicking")
	}

	// People link to their pages.
	b.clickText("Robert De Niro")
	b.wait(`location.pathname === "/person/nm0000134"`)
}

func TestUISeries(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	b := s.browser(desktop)
	b.as("Dana")
	b.open("/title/tt0903747")
	for _, text := range []string{"SERIES", "Breaking Bad", "1 season", "Created by Vince Gilligan", "Play S1 E4",
		"Season 1", "Cancer Man", "Walt tells the rest of his family", "Season 1 · Episode 4", "Subtitles for all episodes"} {
		b.see(text)
	}

	// A series-wide subtitle language: the shared default is set.
	b.set(`select[name=series-subtitles]`, "he")
	var title struct {
		Series []struct {
			Language string `json:"language"`
			Scope    string `json:"scope"`
		} `json:"series_subtitles"`
	}
	for range 50 {
		s.get("/api/titles/tt0903747", dana, http.StatusOK, &title)
		if len(title.Series) > 0 {
			break
		}
		b.wait(`new Promise(r => setTimeout(() => r(true), 50))`)
	}
	if len(title.Series) != 1 || title.Series[0].Language != "he" || title.Series[0].Scope != "series" {
		t.Errorf("series subtitles: %+v", title.Series)
	}

	// Mark the episode watched: the series is done.
	b.click(`button[aria-label="Mark watched: episode 4"]`)
	b.see("You have watched every episode.")
	b.see("Watched")

	// An episode opens the player.
	b.click(`a[aria-label^="Play episode 4"]`)
	b.wait(`location.pathname === "/watch/tt0903747-s01e04"`)
}
