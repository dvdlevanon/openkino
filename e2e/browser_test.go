package e2e

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// findBrowser is Chromium or Chrome on PATH; tests that need one skip
// without it.
func findBrowser(t *testing.T) string {
	t.Helper()
	for _, b := range []string{"chromium", "chromium-browser", "google-chrome-stable", "google-chrome"} {
		if p, err := exec.LookPath(b); err == nil {
			return p
		}
	}
	t.Skip("no Chromium or Chrome on PATH")
	return ""
}

// browser is a headless Chromium on the web UI of a running server. It
// records JavaScript errors; a test fails if the page threw any.
type browser struct {
	t   *testing.T
	s   *server
	ctx context.Context

	mu    sync.Mutex
	errs  []string
	allow []string // console errors a test expects
}

// allowError lets console errors that contain text pass (a page that
// shows a 404 makes the browser log one).
func (b *browser) allowError(text string) {
	b.mu.Lock()
	b.allow = append(b.allow, text)
	b.mu.Unlock()
}

// desktop and phone are the window sizes of the smoke tests.
var (
	desktop = [2]int{1440, 900}
	phone   = [2]int{390, 844}
)

func (s *server) browser(size [2]int) *browser {
	t := s.t
	t.Helper()
	path := findBrowser(t)
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(path), chromedp.NoSandbox, chromedp.WindowSize(size[0], size[1]),
		chromedp.UserDataDir(t.TempDir()), chromedp.Flag("mute-audio", true),
		chromedp.Flag("autoplay-policy", "no-user-gesture-required"), chromedp.Env("HOME="+t.TempDir()))
	actx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancelCtx := chromedp.NewContext(actx)
	b := &browser{t: t, s: s, ctx: ctx}
	var start []chromedp.Action[chromedp.Void]
	if size[0] < 500 {
		// Chrome's windows are at least 500px wide: emulate a phone.
		start = append(start, chromedp.EmulateViewport(int64(size[0]), int64(size[1]), chromedp.EmulateScale(2), chromedp.EmulateMobile))
	}
	if err := chromedp.Do(ctx, start...); err != nil { // starts the browser
		cancelCtx()
		cancelAlloc()
		t.Fatalf("starting %s: %v", path, err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for m, err := range chromedp.Console(ctx) {
			if err != nil {
				return
			}
			if m.Type == chromedp.ConsoleError || m.Type == chromedp.ConsoleException {
				b.mu.Lock()
				if !slices.ContainsFunc(b.allow, func(a string) bool { return strings.Contains(m.String(), a) }) {
					b.errs = append(b.errs, m.String())
				}
				b.mu.Unlock()
			}
		}
	}()
	t.Cleanup(func() {
		b.mu.Lock()
		errs := b.errs
		b.mu.Unlock()
		if len(errs) > 0 {
			t.Errorf("errors in the browser console:\n%s", strings.Join(errs, "\n"))
		}
		cancelCtx()
		cancelAlloc()
		<-done
	})
	return b
}

// void drops an action's value, for run.
func void[T any](a chromedp.Action[T]) chromedp.Action[chromedp.Void] {
	return func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		_, err := a(ctx, t)
		return chromedp.Void{}, err
	}
}

// run runs actions, failing the test with the page's text when one fails.
func (b *browser) run(what string, actions ...chromedp.Action[chromedp.Void]) {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.ctx, 20*time.Second)
	defer cancel()
	if err := chromedp.Do(ctx, actions...); err != nil {
		b.t.Fatalf("%s: %v\npage at %s:\n%s\nserver log:\n%s", what, err, b.location(), b.text(), b.s.log())
	}
}

func (b *browser) location() string {
	ctx, cancel := context.WithTimeout(b.ctx, 3*time.Second)
	defer cancel()
	loc, _ := chromedp.Run(ctx, chromedp.Location())
	return loc
}

// text is the page's visible text.
func (b *browser) text() string {
	ctx, cancel := context.WithTimeout(b.ctx, 3*time.Second)
	defer cancel()
	s, _ := chromedp.Run(ctx, chromedp.Evaluate[string](`document.body ? document.body.innerText : ""`))
	return s
}

// open loads a path of the UI.
func (b *browser) open(path string) {
	b.t.Helper()
	b.run("open "+path, chromedp.Navigate(b.s.URL+path))
}

// wait waits until a JavaScript expression is true. Write it so it is
// false, not an error, while the page is still loading (a?.b).
func (b *browser) wait(expr string) {
	b.t.Helper()
	b.run("wait for "+expr, void(chromedp.Poll[bool](expr, chromedp.WithPollingInterval(50*time.Millisecond))))
}

// see waits until the page shows text.
func (b *browser) see(text string) {
	b.t.Helper()
	b.wait(fmt.Sprintf(`document.body.innerText.includes(%q)`, text))
}

// click clicks, with the mouse, the visible element a CSS selector finds.
func (b *browser) click(selector string) {
	b.t.Helper()
	b.run("click "+selector, chromedp.Click(chromedp.CSS(selector), chromedp.NodeVisible))
}

// clickText clicks, with the mouse, the first visible link or button whose
// text contains text.
func (b *browser) clickText(text string) {
	b.t.Helper()
	// Mark the element in the page, then click it as a person would.
	b.wait(`(() => {
		document.querySelectorAll('[data-e2e-click]').forEach(e => e.removeAttribute('data-e2e-click'));
		const el = [...document.querySelectorAll('a, button')].find(e =>
			e.offsetParent !== null && e.textContent.replace(/\s+/g, ' ').includes(` + jsString(text) + `));
		if (el) el.setAttribute('data-e2e-click', '');
		return !!el;
	})()`)
	b.run(fmt.Sprintf("click %q", text), chromedp.Click(chromedp.CSS(`[data-e2e-click]`), chromedp.NodeVisible))
}

// typeInto types text into the input a CSS selector finds.
func (b *browser) typeInto(selector, text string) {
	b.t.Helper()
	b.run("type into "+selector, chromedp.SendKeys(chromedp.CSS(selector), text, chromedp.NodeVisible))
}

// evalAs runs JavaScript (awaiting a promise) and returns its result.
func evalAs[T any](b *browser, js string) T {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.ctx, 20*time.Second)
	defer cancel()
	v, err := chromedp.Run(ctx, chromedp.Evaluate[T](js, chromedp.EvalAwaitPromise))
	if err != nil {
		b.t.Fatalf("eval %s: %v", js, err)
	}
	return v
}

// drag drags the mouse from the middle of an element by dx pixels.
func (b *browser) drag(selector string, dx float64) {
	b.t.Helper()
	r := evalAs[[]float64](b, `(() => { const r = document.querySelector(`+jsString(selector)+`).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2] })()`)
	x, y := r[0], r[1]
	b.run("drag "+selector,
		chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, x, y),
		chromedp.MouseEvent(input.DispatchMouseEventTypeMousePressed, x, y, chromedp.ButtonLeft, chromedp.ClickCount(1)),
		chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, x+dx/3, y, chromedp.ButtonLeft),
		chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, x+dx*2/3, y, chromedp.ButtonLeft),
		chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, x+dx, y, chromedp.ButtonLeft),
		chromedp.MouseEvent(input.DispatchMouseEventTypeMouseReleased, x+dx, y, chromedp.ButtonLeft, chromedp.ClickCount(1)),
	)
}

// pathname is where the UI is now.
func (b *browser) pathname() string {
	b.t.Helper()
	return evalAs[string](b, `location.pathname + location.search`)
}

// noHorizontalScroll fails when the page is wider than the window.
func (b *browser) noHorizontalScroll() {
	b.t.Helper()
	if over := evalAs[int](b, `document.documentElement.scrollWidth - document.documentElement.clientWidth`); over > 0 {
		b.t.Errorf("%s scrolls sideways by %dpx", b.pathname(), over)
	}
}
