package e2e

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// key clicks a key of the on-screen keyboard: a character, or a named key
// (shift, lang, space, back, enter).
func (b *browser) key(k string) {
	b.t.Helper()
	if len([]rune(k)) == 1 {
		b.click(`[data-keyboard] [data-k=` + jsString(k) + `]`)
		return
	}
	b.click(`[data-keyboard] [data-osk-key="` + k + `"]`)
}

// keys clicks each character of s on the on-screen keyboard.
func (b *browser) keys(s string) {
	b.t.Helper()
	for _, r := range s {
		b.key(string(r))
	}
}

// dragBy drags the mouse from the middle of an element by (dx, dy).
func (b *browser) dragBy(selector string, dx, dy float64) {
	b.t.Helper()
	r := evalAs[[]float64](b, `(() => { const r = document.querySelector(`+jsString(selector)+`).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2] })()`)
	x, y := r[0], r[1]
	b.run("drag "+selector,
		chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, x, y),
		chromedp.MouseEvent(input.DispatchMouseEventTypeMousePressed, x, y, chromedp.ButtonLeft, chromedp.ClickCount(1)),
		chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, x+dx/2, y+dy/2, chromedp.ButtonLeft),
		chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, x+dx, y+dy, chromedp.ButtonLeft),
		chromedp.MouseEvent(input.DispatchMouseEventTypeMouseReleased, x+dx, y+dy, chromedp.ButtonLeft, chromedp.ClickCount(1)),
	)
}

const keyboardOpen = `!!document.querySelector("[data-keyboard]")`

// heatShown: a card of Heat is on the page (its name is Hebrew here).
const heatShown = `!!document.querySelector('main a[href="/title/tt0113277"]')`

// TestAPIKeyboard: a profile's keyboard is "" (only from its button)
// until it asks for "auto"; anything else is a 400.
func TestAPIKeyboard(t *testing.T) {
	s := themeEnv(t)
	dana := s.newProfile("Dana")
	path := "/api/profiles/" + strconv.FormatInt(dana, 10) + "/keyboard"
	var p struct {
		Keyboard string `json:"keyboard"`
	}
	if code := s.do(http.MethodPut, path, dana, map[string]string{"keyboard": "auto"}, &p); code != http.StatusOK || p.Keyboard != "auto" {
		t.Errorf("set auto: %d %+v", code, p)
	}
	for _, bad := range []map[string]string{{"keyboard": "always"}, {"theme": "night"}} {
		if code := s.do(http.MethodPut, path, dana, bad, nil); code != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, code)
		}
	}
	if code := s.do(http.MethodPut, path, dana, map[string]string{"keyboard": ""}, &p); code != http.StatusOK || p.Keyboard != "" {
		t.Errorf("back to the button: %d %+v", code, p)
	}
}

// TestUIKeyboard (at the large UI size): every text field has a keyboard
// button; the floating keyboard types into the field (with the field's
// own handlers: search follows), deletes, switches to Hebrew, sends with Enter, drags and keeps
// its place; "When I type" opens it on focus, a number field gets a
// number pad; a phone has none of it.
func TestUIKeyboard(t *testing.T) {
	s := themeEnv(t)
	noa := s.newProfile("Noa")
	// At the large size the page is zoomed: the drag must still follow the
	// mouse.
	if code := s.do(http.MethodPut, "/api/profiles/"+strconv.FormatInt(noa, 10)+"/ui-size", noa, map[string]string{"size": "large"}, nil); code != http.StatusOK {
		t.Fatalf("large: %d", code)
	}
	b := s.browser(desktop)
	b.as("Noa")
	b.see("Recently added")

	// From the header search's button.
	b.click(`header form .osk-key`)
	b.wait(keyboardOpen + ` && document.activeElement === document.querySelector("header input")`)
	b.wait(`document.querySelector("[data-keyboard]").dataset.layout === "en"`)
	b.keys("heax")
	b.key("back")
	b.key("t")
	b.wait(`document.querySelector("header input").value === "heat"`)
	b.shot("typed")
	b.key("enter")
	b.wait(`!document.querySelector("[data-keyboard]") && location.search === "?q=heat"`)
	b.wait(heatShown)

	// Shift types one capital; the globe moves to Hebrew.
	b.click(`header form .osk-key`)
	b.wait(keyboardOpen)
	b.eval(`(() => { const i = document.querySelector("header input"); i.select(); return true })()`)
	b.key("shift")
	b.keys("hh")
	b.wait(`document.querySelector("header input").value === "Hh"`)
	b.key("back")
	b.key("back")
	b.key("lang")
	b.wait(`document.querySelector("[data-keyboard]").dataset.layout === "he"`)
	b.keys("היט")
	b.wait(`document.querySelector("header input").value === "היט"`)
	b.shot("hebrew")
	b.key("enter")
	b.wait(`location.search === "?q=" + encodeURIComponent("היט")`)
	b.wait(heatShown)

	// Dragged by its bar, it stays where it was put, after a new load too.
	b.click(`header form .osk-key`)
	b.wait(keyboardOpen)
	box := func() []float64 {
		// After its opening animation (it scales a little).
		return evalAs[[]float64](b, `(async () => { const k = document.querySelector("[data-keyboard]");
			await Promise.all(k.getAnimations().map(a => a.finished)); const r = k.getBoundingClientRect(); return [r.top, r.width, innerWidth] })()`)
	}
	top := func() float64 { return box()[0] }
	// The letters span the screen, less a margin (zoomed with the page).
	if r := box(); r[1] < r[2]*0.95 || r[1] >= r[2] {
		t.Errorf("the keyboard is %.0fpx wide in a %.0fpx window", r[1], r[2])
	}
	y0 := top()
	b.dragBy("[data-keyboard] .grip", 0, -200)
	if moved := top() - y0; moved < -201 || moved > -199 {
		t.Errorf("dragged 200px up, the keyboard moved %.1fpx", moved)
	}
	y1 := top()
	b.click(`[data-osk-close]`)
	b.wait(`!document.querySelector("[data-keyboard]")`)
	b.open("/")
	b.click(`header form .osk-key`)
	b.wait(keyboardOpen)
	if y := top(); y < y1-1 || y > y1+1 {
		t.Errorf("after a new load the keyboard is at %.1f, was put at %.1f", y, y1)
	}
	// Clicking elsewhere closes it.
	b.click(`.logo`)
	b.wait(`!document.querySelector("[data-keyboard]")`)

	// When I type: any field opens it on focus; a number field has a pad.
	b.click(`.themes .toggle`)
	b.wait(`document.querySelector('[data-keyboard-pick="button"]')?.getAttribute("aria-checked") === "true"`)
	b.click(`[data-keyboard-pick="auto"]`)
	b.wait(`document.querySelector('[data-keyboard-pick="auto"]').getAttribute("aria-checked") === "true"`)
	b.click(`.themes .toggle`)
	b.click(`header input`)
	b.wait(keyboardOpen)
	b.open("/browse")
	b.clickText("Year")
	b.click(`.year input`)
	b.wait(keyboardOpen + ` && document.querySelector("[data-keyboard]").dataset.layout === "numpad"`)
	b.shot("numpad")
	b.keys("1995")
	b.key("enter")
	b.wait(`!document.querySelector("[data-keyboard]") && location.search.includes("1995")`)
	b.wait(heatShown)

	// Every text field has the button: the new profile's name too.
	b.open("/profiles")
	b.clickText("Add profile")
	b.click(`input[name="profile-name"] + .osk-key`)
	b.wait(keyboardOpen)
	b.keys("ab")
	b.wait(`document.querySelector('input[name="profile-name"]').value === "ab"`)

	// A phone has its own keyboard.
	pb := s.browser(phone)
	// A phone's screen is touched: (hover: none) and (pointer: coarse).
	pb.run("touch", chromedp.EmulateViewport(int64(phone[0]), int64(phone[1]), chromedp.EmulateScale(2), chromedp.EmulateMobile, chromedp.EmulateTouch))
	pb.as("Noa")
	pb.wait(`matchMedia("(hover: none) and (pointer: coarse)").matches`)
	pb.see("Recently added")
	pb.open("/search")
	pb.wait(`!!document.querySelector(".box input")`)
	pb.eval(`getComputedStyle(document.querySelector(".box .osk-key")).display === "none"`)
	pb.click(`.box input`)
	pb.eval(`!document.querySelector("[data-keyboard]")`)
}
