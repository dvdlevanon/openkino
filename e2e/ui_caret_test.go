package e2e

import "testing"

// TestUICaret: a text cursor shows only where one can type. With the
// browser's caret browsing on (F7) it would otherwise blink in any text
// clicked, the subtitles over the video included.
func TestUICaret(t *testing.T) {
	s := libraryEnv(t).serve()
	b := s.browser(desktop)
	b.as("Guest")
	// The elements whose cursor is wrong: seen in a text, or unseen in a field.
	const wrong = `[...document.querySelectorAll("body, body *")].filter(e => {
		const field = e.matches("input, textarea");
		const hidden = getComputedStyle(e).caretColor === "rgba(0, 0, 0, 0)";
		return field === hidden || e.isContentEditable;
	}).map(e => e.tagName + "." + e.className).join(", ")`
	check := func(page string) {
		t.Helper()
		if got := evalAs[string](b, wrong); got != "" {
			t.Errorf("%s: text cursor wrong in %s", page, got)
		}
	}
	for _, page := range []string{"/", "/title/tt0113277", "/search?q=heat", "/browse", "/people", "/history", "/queue"} {
		b.open(page)
		b.wait(`!!document.querySelector("main")?.innerText.trim()`)
		check(page)
	}
	b.open("/search?q=heat")
	b.wait(`!!document.querySelector('input[type="search"]')`)
	check("the search field")

	b.open("/watch/tt0113277")
	b.wait(`!!document.querySelector("video") && document.querySelector("video").readyState >= 1`)
	b.eval(`(() => { document.querySelector("video").pause(); return true })()`)
	b.seekTo(0.5)
	b.cue("אל תיקשר לשום דבר")
	check("the player")
	b.wait(`getComputedStyle(document.querySelector(".cue")).userSelect === "none"`)
	b.clickText("Audio & subtitles")
	b.see("Sync")
	check("the player's panel")
}
