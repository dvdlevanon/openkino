package e2e

import (
	"net/http"
	"testing"
)

// TestUIPhone: every screen at phone width, one column with the bottom
// tab bar, nothing wider than the screen, and the controls big enough to
// tap.
func TestUIPhone(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	s.do(http.MethodPut, "/api/progress/tt0903747-s01e04", dana, map[string]int64{"position_ms": 500, "duration_ms": 2000}, nil)
	b := s.browser(phone)
	b.open("/")
	b.see("Who's watching?")
	if w := evalAs[int](b, `innerWidth`); w != phone[0] {
		t.Fatalf("window is %dpx wide", w)
	}
	b.noHorizontalScroll()
	b.as("Dana")

	// Header: logo, search button, profile; the sections are in the tab bar.
	tabbar := `getComputedStyle(document.querySelector('.tabbar')).display === "grid"`
	headerNav := `getComputedStyle(document.querySelector('nav.sections')).display === "none"`
	tappable := `[...document.querySelectorAll('.tabbar a, header a, header button')]
		.filter(e => e.offsetParent !== null).every(e => e.getBoundingClientRect().height >= 44 && e.getBoundingClientRect().width >= 44)`

	for _, p := range []struct{ path, text string }{
		{"/", "Continue watching"},
		{"/title/tt0113277", "Obsessive master thief"},
		{"/title/tt0903747", "Cancer Man"},
		{"/person/nm0000134", "Robert De Niro"},
		{"/company/tmdb-508", "Regency Enterprises"},
		{"/browse", "Everything"},
		{"/browse?decade=1990", "1990s"},
		{"/history", "Breaking Bad"},
		{"/search?q=heat", "Movies and series"},
	} {
		b.open(p.path)
		b.see(p.text)
		b.wait(`!document.querySelector('[aria-busy=true]')`)
		b.wait(tabbar)
		b.wait(headerNav)
		b.wait(tappable)
		b.noHorizontalScroll()
	}

	// The tab bar goes places.
	b.open("/")
	b.click(`.tabbar a[href="/browse"]`)
	b.wait(`location.pathname === "/browse"`)
	b.see("Breaking Bad")
	b.wait(`document.querySelector('.tabbar a[aria-current=page]')?.textContent.trim() === "Browse"`)
	b.click(`.tabbar a[href="/people"]`)
	b.see("Al Pacino")
	b.noHorizontalScroll()

	// Search from its own page.
	b.click(`header a[aria-label=Search]`)
	b.wait(`location.pathname === "/search"`)
	b.typeInto(`input[aria-label="Search the library"]`, "Pacino")
	b.see("Al Pacino")
	b.noHorizontalScroll()

	// The player: no tab bar; the panel is a sheet under the video.
	b.open("/watch/tt0113277")
	b.wait(`!document.querySelector('.tabbar')`)
	b.seekTo(0.5)
	b.cue("אל תיקשר")
	b.clickText("Audio & subtitles")
	b.see("Sync")
	b.wait(`(() => { const p = document.querySelector('.panel').getBoundingClientRect(),
		v = document.querySelector('video').getBoundingClientRect(); return p.width === innerWidth && p.top >= v.bottom - 1 })()`)
	b.noHorizontalScroll()
	b.click(`button[aria-label="Subtitles 1 second later"]`)
	b.cue("")
}
