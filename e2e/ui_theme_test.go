package e2e

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// themeEnv: Heat in the library, served, with two interface and two
// metadata languages (the language menu in the top bar too).
func themeEnv(t *testing.T) *server {
	t.Helper()
	e := newEnv(t)
	e.WriteConfig(strings.Replace(e.Config(), "metadata: [en]", "metadata: [he, en]\n  ui: [en, he]", 1))
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	return e.serve()
}

// TestAPITheme: a profile's theme is "" (its colour's) until it picks
// one of the themes; anything else is a 400.
func TestAPITheme(t *testing.T) {
	s := themeEnv(t)
	dana := s.newProfile("Dana")
	path := "/api/profiles/" + strconv.FormatInt(dana, 10) + "/theme"
	var p struct {
		Theme string `json:"theme"`
		Color string `json:"color"`
	}
	s.get("/api/profiles", dana, http.StatusOK, nil)
	if code := s.do(http.MethodPut, path, dana, map[string]string{"theme": "candy"}, &p); code != http.StatusOK || p.Theme != "candy" {
		t.Errorf("set candy: %d %+v", code, p)
	}
	var ps []struct {
		ID    int64  `json:"id"`
		Theme string `json:"theme"`
	}
	s.get("/api/profiles", dana, http.StatusOK, &ps)
	for _, q := range ps {
		if q.ID == dana && q.Theme != "candy" {
			t.Errorf("profiles: %+v", ps)
		}
	}
	for _, bad := range []map[string]string{{"theme": "neon"}, {"language": "he"}} {
		if code := s.do(http.MethodPut, path, dana, bad, nil); code != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, code)
		}
	}
	if code := s.do(http.MethodPut, path, dana, map[string]string{"theme": ""}, &p); code != http.StatusOK || p.Theme != "" {
		t.Errorf("back to the colour's: %d %+v", code, p)
	}
	if code := s.do(http.MethodPut, "/api/profiles/999/theme", dana, map[string]string{"theme": "night"}, nil); code != http.StatusNotFound {
		t.Errorf("no such profile: %d", code)
	}
}

// TestUITheme: a profile starts in its colour's theme; the top bar's
// drawer changes it at once, the accent and background follow, and a new
// page load keeps it.
func TestUITheme(t *testing.T) {
	s := themeEnv(t)
	var p profileJSON
	if code := s.do(http.MethodPost, "/api/profiles", 0, map[string]string{"name": "Noa", "color": "#7FB7E8"}, &p); code != http.StatusCreated {
		t.Fatalf("create profile: %d", code)
	}
	b := s.browser(desktop)
	b.as("Noa")
	b.open("/")
	b.wait(`document.documentElement.dataset.theme === "night"`)
	b.wait(`getComputedStyle(document.documentElement).getPropertyValue("--accent").trim() === "#7fb7e8"`)
	b.shot("night")

	b.click(`.themes .toggle`)
	b.wait(`document.querySelectorAll("[data-theme-pick]").length === 8`)
	b.wait(`document.querySelector('[data-theme-pick="night"]').getAttribute("aria-checked") === "true"`)
	b.shot("drawer")
	b.click(`[data-theme-pick="candy"]`)
	b.wait(`document.documentElement.dataset.theme === "candy"`)
	b.wait(`getComputedStyle(document.querySelector(".logo")).color === "rgb(242, 141, 178)"`)
	b.wait(`getComputedStyle(document.documentElement).backgroundColor === "rgb(18, 13, 17)"`)
	b.wait(`getComputedStyle(document.body, "::after").maskImage.includes("svg")`)
	b.shot("candy")

	b.open("/title/tt0113277") // a new page load: still candy
	b.wait(`document.documentElement.dataset.theme === "candy" && !!document.querySelector("h1")`)
	b.shot("candy-title")
	for _, id := range []string{"cinema", "forest", "sunset", "dusk", "sunny", "plain"} {
		b.click(`.themes .toggle`)
		b.click(`[data-theme-pick="` + id + `"]`)
		b.wait(`document.documentElement.dataset.theme === "` + id + `"`)
		b.run("close", chromedp.KeyEvent("\x1b"))
		b.wait(`!document.querySelector(".themes .drawer")`)
		b.open("/")
		b.wait(`!!document.querySelector(".decide")`)
		b.shot(id)
	}

	pb := s.browser(phone)
	pb.as("Noa")
	pb.open("/")
	pb.wait(`document.documentElement.dataset.theme === "plain"`) // the profile's, not the browser's
	pb.click(`.themes .toggle`)
	pb.wait(`document.querySelectorAll("[data-theme-pick]").length === 8`)
	pb.noHorizontalScroll()
	pb.shot("phone-drawer")
	// The top bar keeps every icon tappable beside the language menu.
	pb.wait(`!!document.querySelector("button.lang") && [...document.querySelectorAll("header a, header button")]
		.filter(e => e.offsetParent !== null).every(e => e.getBoundingClientRect().width >= 44 && e.getBoundingClientRect().height >= 44)`)
}

// shot saves a screenshot to $OPENKINO_SHOTS (when set), for a person to
// look at.
func (b *browser) shot(name string) {
	b.t.Helper()
	dir := os.Getenv("OPENKINO_SHOTS")
	if dir == "" {
		return
	}
	time.Sleep(300 * time.Millisecond) // images in
	ctx, cancel := context.WithTimeout(b.ctx, 20*time.Second)
	defer cancel()
	png, err := chromedp.Run(ctx, chromedp.CaptureScreenshot())
	if err != nil {
		b.t.Fatalf("screenshot: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, b.t.Name()+"-"+name+".png"), png, 0o644); err != nil {
		b.t.Fatal(err)
	}
}

// TestUISize: the drawer's five zoom presets and its smaller and bigger
// steps (10%, from 30% to 400%) zoom the whole page and are saved in the
// profile; rows still drag under the mouse, the player fills the screen
// below the bar, and a phone (at most 110%) stays tappable without
// sideways scroll.
func TestUISize(t *testing.T) {
	s := libraryEnv(t).serve()
	noa := s.newProfile("Noa")
	path := "/api/profiles/" + strconv.FormatInt(noa, 10) + "/zoom"
	for _, bad := range []any{map[string]int{"percent": 29}, map[string]int{"percent": 401}, map[string]string{"size": "large"}, map[string]any{}} {
		if code := s.do(http.MethodPut, path, noa, bad, nil); code != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, code)
		}
	}
	var p struct {
		Zoom int `json:"ui_zoom"`
	}
	if code := s.do(http.MethodPut, path, noa, map[string]int{"percent": 400}, &p); code != http.StatusOK || p.Zoom != 400 {
		t.Errorf("400%%: %d %+v", code, p)
	}
	if code := s.do(http.MethodPut, path, noa, map[string]int{"percent": 100}, &p); code != http.StatusOK || p.Zoom != 100 {
		t.Errorf("back to 100%%: %d %+v", code, p)
	}
	b := s.browser(desktop)
	b.as("Noa")
	b.see("Recently added")
	b.wait(`document.documentElement.dataset.zoom === "100"`)
	logo := func() float64 {
		return evalAs[float64](b, `document.querySelector(".logo").getBoundingClientRect().height`)
	}
	normal := logo()
	b.shot("normal")
	zoomIs := func(z int, ratio float64) {
		t.Helper()
		b.wait(`document.documentElement.dataset.zoom === "` + strconv.Itoa(z) + `" && document.querySelector("[data-zoom-now]")?.textContent === "` + strconv.Itoa(z) + `%"`)
		if r := logo() / normal; r < ratio-0.01 || r > ratio+0.01 {
			t.Errorf("%d%%: the logo is %.2f times normal, want %.2f", z, r, ratio)
		}
	}

	b.click(`.themes .toggle`)
	b.wait(`document.querySelectorAll("[data-zoom-pick]").length === 5 && document.querySelector('[data-zoom-pick="100"]').getAttribute("aria-checked") === "true"`)
	b.click(`[data-zoom-pick="150"]`)
	zoomIs(150, 1.5)
	b.shot("large-drawer")
	b.click(`[data-zoom-pick="80"]`)
	zoomIs(80, 0.8)
	// Smaller and bigger, a step at a time.
	b.click(`[data-zoom="out"]`)
	zoomIs(70, 0.7)
	for range 4 {
		b.click(`[data-zoom="out"]`)
	}
	zoomIs(30, 0.3)
	b.wait(`document.querySelector('[data-zoom="out"]').disabled`)
	// Quick clicks are saved in order: the server has the last one.
	// (Polling waits for no promise: each poll asks, the next sees the answer.)
	b.wait(`(fetch("/api/profiles").then(r => r.json()).then(ps => window.savedZoom = ps.find(p => p.name === "Noa").ui_zoom), window.savedZoom === 30)`)
	b.click(`[data-zoom-pick="125"]`)
	zoomIs(125, 1.25)
	b.click(`[data-zoom="in"]`)
	zoomIs(130, 1.3)
	b.click(`[data-zoom-pick="125"]`)
	zoomIs(125, 1.25)
	b.run("close", chromedp.KeyEvent("\x1b"))
	b.noHorizontalScroll()

	// A dragged row follows the mouse at this size too.
	b.eval(`(() => { const sc = [...document.querySelectorAll(".scroller")].find(s => s.querySelector(".track").children.length > 1); sc.id = "wide"; sc.style.width = "200px"; sc.scrollIntoView({ block: "center" }); return true })()`)
	// Scrolled in, once the row is wide enough to scroll (its cards may
	// still be laying out at the new zoom).
	b.wait(`(() => { const tr = document.querySelector("#wide .track"); tr.scrollLeft = 150; return tr.scrollLeft >= 149 })()`)
	card := `document.querySelector("#wide .track").lastElementChild.getBoundingClientRect().x`
	x0 := evalAs[float64](b, card)
	b.drag("#wide .track", 60)
	if moved := evalAs[float64](b, card) - x0; moved < 59 || moved > 61 {
		t.Errorf("the mouse moved 60px, the card %.1fpx", moved)
	}

	// A new load keeps it; the player still fills the screen below the
	// top bar.
	b.open("/watch/tt0113277")
	b.wait(`document.documentElement.dataset.zoom === "125" && !!document.querySelector(".player")`)
	b.wait(playerUnderBar)
	b.shot("large-player")

	// The phone: the same profile, at most 110% there, still fits.
	pb := s.browser(phone)
	pb.as("Noa")
	pb.see("Recently added")
	pb.wait(`document.documentElement.dataset.zoom === "125" && getComputedStyle(document.documentElement).zoom === "1.1"`)
	pb.noHorizontalScroll()
	pb.wait(`[...document.querySelectorAll("header a, header button, .tabbar a")].filter(e => e.offsetParent !== null)
		.every(e => e.getBoundingClientRect().width >= 44 && e.getBoundingClientRect().height >= 44)`)
	pb.click(`.themes .toggle`)
	pb.wait(`!!document.querySelector('[data-zoom-pick="125"]')`)
	pb.noHorizontalScroll()
	pb.shot("phone-large-drawer")
}
