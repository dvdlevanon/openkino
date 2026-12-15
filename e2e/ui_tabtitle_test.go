package e2e

import "testing"

// TestUITabTitle: the browser tab names the page on every move in the
// app, home included, and never keeps the last page's name.
func TestUITabTitle(t *testing.T) {
	s := libraryEnv(t).serve()
	b := s.browser(desktop)
	b.open("/profiles")
	b.wait(`document.title === "Who's watching? · openkino"`)
	b.as("Guest")
	b.wait(`document.title === "Home · openkino"`)

	tab := func(link, want string) {
		t.Helper()
		b.click(link)
		b.wait(`document.title === ` + jsString(want))
	}
	tab(`a[href="/title/tt0113277"]`, "Heat · openkino")
	tab(`a[href="/person/nm0000520"]`, "Michael Mann · openkino")
	tab(`a.logo`, "Home · openkino")
	tab(`nav a[href="/shelves"]`, "Shelves · openkino")
	tab(`nav a[href="/people"]`, "People · openkino")
	tab(`a.logo`, "Home · openkino")
	tab(`a[href="/title/tt0113277"]`, "Heat · openkino")
	// Back in the browser: the page before is named again.
	b.eval(`(history.back(), true)`)
	b.wait(`location.pathname === "/" && document.title === "Home · openkino"`)
	// Back kept the scroll, and the tabs are at the top: up, as a person
	// would (the wheel stops a restore still in progress).
	b.eval(`(dispatchEvent(new Event("wheel")), scrollTo(0, 0), true)`)
	b.wait(`scrollY === 0`)
	tab(`nav a[href="/browse"]`, "Everything · openkino")
}
