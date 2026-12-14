package e2e

import "testing"

// playerUnderBar: the player fills the window from the top bar's bottom
// edge down.
const playerUnderBar = `(() => {
	const h = document.querySelector("header")?.getBoundingClientRect(), p = document.querySelector(".player")?.getBoundingClientRect();
	return !!h && !!p && h.top === 0 && h.height > 40 && Math.abs(p.top - h.bottom) < 2 && Math.abs(p.width - innerWidth) < 2 && Math.abs(p.bottom - innerHeight) < 2
})()`

// headerAtTop: the top bar is on screen, at the top.
const headerAtTop = `(() => { const r = document.querySelector("header")?.getBoundingClientRect(); return !!r && r.top === 0 && r.height > 40 })()`

// TestUITopBar: the top bar (one row: no section tabs) stays at the top
// of the window while a page scrolls, and on the player, whose picture
// starts below it; full screen covers it. The section tabs are under it,
// scroll away with the page, and are not on the player.
func TestUITopBar(t *testing.T) {
	s := libraryEnv(t).serve()
	s.newProfile("Dana")
	b := s.browser(desktop)
	b.as("Dana")
	b.see("Recently added")

	// A long page, scrolled to its end.
	b.open("/browse")
	b.wait(`!!document.querySelector("main a[href='/title/tt0113277']")`)
	b.eval(`(document.querySelector("main").style.paddingBottom = "3000px", scrollTo(0, 2000), scrollY > 1000)`)
	b.wait(headerAtTop + ` && !document.querySelector("header a[href='/series']")`)
	b.wait(`(() => { const n = document.querySelector("nav.sections").getBoundingClientRect(); return n.bottom <= 0 })()`)
	b.shot("scrolled")
	b.eval(`(scrollTo(0, 0), true)`)
	b.wait(`(() => { const h = document.querySelector("header").getBoundingClientRect(), n = document.querySelector("nav.sections").getBoundingClientRect(); return Math.abs(n.top - h.bottom) < 2 })()`)
	b.click(`nav.sections a[href="/series"]`)
	b.wait(`location.pathname === "/series"`)

	// On the player: the bar, then the picture to the window's bottom.
	b.open("/watch/tt0113277")
	b.wait(playerUnderBar + ` && !document.querySelector("nav.sections")`)
	b.shot("player")
	b.click(`header .logo`)
	b.wait(`location.pathname === "/" && !!document.querySelector("nav.sections")`)

	// Full screen is the picture alone.
	b.open("/watch/tt0113277")
	b.wait(playerUnderBar)
	b.click(`.player button[aria-label="Full screen"]`)
	b.wait(`document.fullscreenElement === document.querySelector(".player") &&
		Math.abs(document.querySelector(".player").getBoundingClientRect().top) < 1`)

	// A phone keeps its one-row bar on the player too.
	pb := s.browser(phone)
	pb.as("Dana")
	pb.open("/watch/tt0113277")
	pb.wait(playerUnderBar)
	pb.noHorizontalScroll()
}
