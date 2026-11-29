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

// TestUISize: the drawer's three sizes zoom the whole page, are saved in
// the profile, keep rows dragging under the mouse, the player filling the
// screen and the phone's top bar tappable without sideways scroll.
func TestUISize(t *testing.T) {
	s := libraryEnv(t).serve()
	noa := s.newProfile("Noa")
	path := "/api/profiles/" + strconv.FormatInt(noa, 10) + "/ui-size"
	for _, bad := range []map[string]string{{"size": "huge"}, {"theme": "night"}} {
		if code := s.do(http.MethodPut, path, noa, bad, nil); code != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, code)
		}
	}
	b := s.browser(desktop)
	b.as("Noa")
	b.see("Recently added")
	b.wait(`document.documentElement.dataset.size === "normal"`)
	logo := func() float64 {
		return evalAs[float64](b, `document.querySelector(".logo").getBoundingClientRect().height`)
	}
	normal := logo()
	b.shot("normal")

	b.click(`.themes .toggle`)
	b.wait(`document.querySelector('[data-size-pick="normal"]').getAttribute("aria-checked") === "true"`)
	b.click(`[data-size-pick="large"]`)
	b.wait(`document.documentElement.dataset.size === "large"`)
	if r := logo() / normal; r < 1.24 || r > 1.26 {
		t.Errorf("large: the logo is %.2f times normal, want 1.25", r)
	}
	b.shot("large-drawer")
	b.click(`[data-size-pick="small"]`)
	b.wait(`document.documentElement.dataset.size === "small"`)
	if r := logo() / normal; r < 0.89 || r > 0.91 {
		t.Errorf("small: the logo is %.2f times normal, want 0.9", r)
	}
	b.click(`[data-size-pick="large"]`)
	b.wait(`document.documentElement.dataset.size === "large"`)
	b.run("close", chromedp.KeyEvent("\x1b"))
	b.noHorizontalScroll()

	// A dragged row follows the mouse at this size too.
	b.eval(`(() => { const sc = [...document.querySelectorAll(".scroller")].find(s => s.querySelector(".track").children.length > 1); sc.id = "wide"; sc.style.width = "200px"; sc.scrollIntoView({ block: "center" }); return true })()`)
	b.eval(`(document.querySelector("#wide .track").scrollLeft = 150, true)`)
	card := `document.querySelector("#wide .track").lastElementChild.getBoundingClientRect().x`
	x0 := evalAs[float64](b, card)
	b.drag("#wide .track", 60)
	if moved := evalAs[float64](b, card) - x0; moved < 59 || moved > 61 {
		t.Errorf("the mouse moved 60px, the card %.1fpx", moved)
	}

	// A new load keeps it; the player still fills the screen.
	b.open("/watch/tt0113277")
	b.wait(`document.documentElement.dataset.size === "large" && !!document.querySelector(".player")`)
	b.eval(`(() => { const r = document.querySelector(".player").getBoundingClientRect(); return Math.abs(r.width - innerWidth) < 2 && Math.abs(r.height - innerHeight) < 2 })()`)
	b.shot("large-player")

	// The phone: the same profile, large, still fits.
	pb := s.browser(phone)
	pb.as("Noa")
	pb.see("Recently added")
	pb.wait(`document.documentElement.dataset.size === "large"`)
	pb.noHorizontalScroll()
	pb.wait(`[...document.querySelectorAll("header a, header button, .tabbar a")].filter(e => e.offsetParent !== null)
		.every(e => e.getBoundingClientRect().width >= 44 && e.getBoundingClientRect().height >= 44)`)
	pb.click(`.themes .toggle`)
	pb.wait(`!!document.querySelector('[data-size-pick="large"]')`)
	pb.noHorizontalScroll()
	pb.shot("phone-large-drawer")
}
