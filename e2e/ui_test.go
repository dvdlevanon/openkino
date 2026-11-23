package e2e

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// TestUIServed: the binary serves the built UI, its assets cached for good
// and index.html for any app path (the client routes).
func TestUIServed(t *testing.T) {
	s := libraryEnv(t).serve()
	resp, body := fetch(t, s.URL+"/title/tt0113277", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `<div id="app">`) || resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("deep link: %d %v\n%s", resp.StatusCode, resp.Header, body)
	}
	m := regexp.MustCompile(`src="(/assets/[^"]+\.js)"`).FindSubmatch(body)
	if m == nil {
		t.Fatalf("no script in index.html:\n%s", body)
	}
	resp, js := fetch(t, s.URL+string(m[1]), nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "javascript") ||
		!strings.Contains(resp.Header.Get("Cache-Control"), "immutable") || len(js) == 0 {
		t.Errorf("asset: %d %v", resp.StatusCode, resp.Header)
	}
	for _, p := range []string{"/assets/nope.js", "/nope.png", "/media/tt0113277/subs/", "/media", "/img/title/tt0113277/"} {
		if resp, _ := fetch(t, s.URL+p, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: %d", p, resp.StatusCode)
		}
	}
	req, _ := http.NewRequest(http.MethodPost, s.URL+"/", nil)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, r.Body)
	r.Body.Close()
	if r.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /: %d", r.StatusCode)
	}
}

// TestUIProfiles: pick a profile, stay on it across reloads, add one.
func TestUIProfiles(t *testing.T) {
	s := libraryEnv(t).serve()
	b := s.browser(desktop)

	b.open("/")
	b.see("Who's watching?")
	b.see("History not saved") // the guest
	b.clickText("Guest")
	b.wait(`!!document.querySelector('[aria-label="Switch profile (Guest)"]')`)
	if p := b.pathname(); p != "/" {
		t.Errorf("after picking: at %s", p)
	}

	// Remembered across a reload and a deep link.
	b.open("/no/such/page")
	b.see("Nothing here")
	b.wait(`!!document.querySelector('[aria-label="Switch profile (Guest)"]')`)

	// Switch: add a profile, pick it.
	b.click(`[aria-label="Switch profile (Guest)"]`)
	b.see("Who's watching?")
	b.clickText("Add profile")
	b.typeInto(`form input[maxlength="40"]`, "Dana")
	b.clickText("Create")
	b.see("Dana")
	b.clickText("Dana")
	b.wait(`!!document.querySelector('[aria-label="Switch profile (Dana)"]')`)
	var profiles []struct {
		Name string `json:"name"`
	}
	s.get("/api/profiles", 0, http.StatusOK, &profiles)
	if len(profiles) != 2 {
		t.Errorf("profiles: %+v", profiles)
	}
}
