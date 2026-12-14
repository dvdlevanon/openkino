package e2e

import (
	"net/http"
	"slices"
	"testing"
)

// TestUILater: a profile puts titles on Watch later from a title's page
// and from a card, finds them on home's row and on their own page, and
// takes one off with its ✕; another profile's list is its own.
func TestUILater(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	s.newProfile("Noa")
	later := func() []string {
		var list []summaryJSON
		s.get("/api/later", dana, http.StatusOK, &list)
		out := ids(list)
		slices.Sort(out)
		return out
	}

	b := s.browser(desktop)
	b.as("Dana")

	// From the movie's page.
	b.open("/title/tt0113277")
	b.click(`button.later[data-later="tt0113277"]`)
	b.wait(`document.querySelector('button.later[data-later="tt0113277"]').getAttribute('aria-pressed') === "true"`)
	b.see("On Watch later")
	b.shot("movie")
	until(t, "Heat saved", func() bool { return slices.Equal(later(), []string{"tt0113277"}) })

	// Home has the row, after Continue watching; the series is added from
	// its card in another row, and the row follows.
	b.open("/")
	b.wait(`!!document.querySelector('[aria-labelledby="row-later"] a.card[href="/title/tt0113277"]')`)
	b.click(`[aria-labelledby^="genre-"] button.mark[data-later="tt0903747"]`)
	b.wait(`!!document.querySelector('[aria-labelledby="row-later"] a.card[href="/title/tt0903747"]')`)
	until(t, "Breaking Bad saved", func() bool { return slices.Equal(later(), []string{"tt0113277", "tt0903747"}) })
	// Every card of it shows it on the list.
	b.wait(`[...document.querySelectorAll('button.mark[data-later="tt0903747"]')].every(m => m.getAttribute('aria-pressed') === "true")`)
	b.shot("home")

	// Its own page, from the section tab: both, and the ✕ takes one off.
	b.click(`nav.sections a[href="/later"]`)
	b.wait(`location.pathname === "/later" && document.querySelectorAll('.results a.card').length === 2`)
	b.see("2 titles")
	b.shot("page")
	// On a phone, the list is a tab of the bottom bar.
	pb := s.browser(phone)
	pb.as("Dana")
	pb.click(`.tabbar a[href="/later"]`)
	pb.wait(`document.querySelectorAll('.results a.card').length === 2`)
	pb.noHorizontalScroll()
	pb.shot("phone")
	b.click(`[data-remove="tt0113277"]`)
	b.wait(`document.querySelectorAll('.results a.card').length === 1`)
	until(t, "Heat taken off", func() bool { return slices.Equal(later(), []string{"tt0903747"}) })

	// From the series' page, off again: the page says the list is empty.
	b.open("/title/tt0903747")
	b.click(`button.later[data-later="tt0903747"]`)
	b.wait(`document.querySelector('button.later[data-later="tt0903747"]').getAttribute('aria-pressed') === "false"`)
	until(t, "the list empty", func() bool { return len(later()) == 0 })
	b.open("/later")
	b.see("Nothing to watch later yet.")
	b.shot("empty")

	// Noa's list is her own; the guest has none and no buttons.
	s.do(http.MethodPut, "/api/later/tt0113277", dana, nil, nil)
	b.as("Noa")
	b.open("/later")
	b.see("Nothing to watch later yet.")
	b.as("Guest")
	b.open("/title/tt0113277")
	b.see("Heat")
	b.eval(`!document.querySelector('[data-later]')`)
}
