package e2e

import (
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
)

// playableEnv is the library with Thief (1981), another Michael Mann
// film, waiting for its encode as HEVC, which browsers may not play.
func playableEnv(t *testing.T) *server {
	t.Helper()
	e := libraryEnv(t)
	e.cloneHeat("tt0083190", "Thief", 1981)
	path := filepath.Join(e.Path("library", "movies", "thief-tt0083190"), "meta.json")
	m, err := meta.LoadAs[*meta.Movie](path)
	if err != nil {
		t.Fatal(err)
	}
	m.Video.Probe.Video.Codec = "hevc"
	if _, err := meta.Save(path, m); err != nil {
		t.Fatal(err)
	}
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	return e.serve()
}

// TestPlayableOnly: a profile that shows only what plays now finds no
// title a browser cannot play in its lists (search, a person's films,
// Continue watching),
// though the title still opens by its id; the top bar's toggle switches it.
func TestPlayableOnly(t *testing.T) {
	s := playableEnv(t)
	dana := s.newProfile("Dana")
	path := "/api/profiles/" + strconv.FormatInt(dana, 10) + "/show"
	if code := s.do(http.MethodPut, path, dana, map[string]string{"show": "everything"}, nil); code != http.StatusBadRequest {
		t.Errorf("a bad choice: %d, want 400", code)
	}

	// Started, so it waits under Continue watching.
	if code := s.do(http.MethodPut, "/api/progress/tt0083190", dana, map[string]int64{"position_ms": 10000, "duration_ms": 60000}, nil); code != http.StatusOK {
		t.Fatalf("progress: %d", code)
	}
	resuming := func() bool {
		var h struct {
			Continue []struct {
				VideoID string `json:"video_id"`
			} `json:"continue"`
		}
		s.get("/api/home", dana, http.StatusOK, &h)
		return slices.ContainsFunc(h.Continue, func(x struct {
			VideoID string `json:"video_id"`
		}) bool {
			return x.VideoID == "tt0083190"
		})
	}
	if !resuming() {
		t.Fatal("thief is not under Continue watching")
	}
	found := func() (search, person bool) {
		var sr struct {
			Titles []summaryJSON `json:"titles"`
		}
		s.get("/api/search?q=thief", dana, http.StatusOK, &sr)
		var p struct {
			Titles map[string][]struct {
				ID string `json:"id"`
			} `json:"titles"`
		}
		s.get("/api/people/nm0000520", dana, http.StatusOK, &p)
		return slices.ContainsFunc(sr.Titles, func(x summaryJSON) bool { return x.ID == "tt0083190" }),
			slices.ContainsFunc(p.Titles["director"], func(x struct {
				ID string `json:"id"`
			}) bool {
				return x.ID == "tt0083190"
			})
	}
	if a, b := found(); !a || !b {
		t.Fatalf("everything shown: search %v, person %v", a, b)
	}
	var p struct {
		Show string `json:"show"`
	}
	if code := s.do(http.MethodPut, path, dana, map[string]string{"show": "playable"}, &p); code != http.StatusOK || p.Show != "playable" {
		t.Fatalf("show playable: %d %+v", code, p)
	}
	if a, b := found(); a || b || resuming() {
		t.Errorf("only what plays: search %v, person %v, continue %v", a, b, resuming())
	}
	s.get("/api/titles/tt0083190", dana, http.StatusOK, nil)
	if code := s.do(http.MethodPut, path, dana, map[string]string{"show": ""}, &p); code != http.StatusOK || p.Show != "" {
		t.Fatalf("show all: %d %+v", code, p)
	}

	b := s.browser(desktop)
	b.as("Dana")
	b.open("/person/nm0000520")
	b.see("Thief")
	b.click(`button[aria-label="Show only what plays now"]`)
	b.wait(`!!document.querySelector('[data-playable-only]') && !document.body.innerText.includes("Thief") && document.body.innerText.includes("Heat")`)
	b.click(`[data-playable-only]`)
	b.wait(`!document.querySelector('[data-playable-only]') && document.body.innerText.includes("Thief")`)
}

// TestUIBack: the top bar's and the player's Back go back in the browser's history
// when the app came from a page (no new entry), else to the title;
// going back returns to where the page was scrolled.
func TestUIBack(t *testing.T) {
	s := libraryEnv(t).serve()
	s.newProfile("Dana")
	b := s.browser(desktop)
	b.as("Dana")

	b.open("/title/tt0113277")
	b.see("Heat")
	length := evalAs[int](b, `history.length`)
	b.click(`a.play`)
	b.wait(`location.pathname === "/watch/tt0113277"`)
	b.click(`a[aria-label="Back"]`)
	b.wait(`location.pathname === "/title/tt0113277"`)
	b.eval(`history.state.n === 0 && history.length === ` + strconv.Itoa(length+1)) // the watch page is ahead, not behind
	b.eval(`(history.forward(), true)`)
	b.wait(`location.pathname === "/watch/tt0113277"`)

	// Opened directly, Back has nothing behind: it goes to the title.
	b.open("/watch/tt0113277")
	b.wait(`!!document.querySelector('video')`)
	length = evalAs[int](b, `history.length`)
	b.click(`a[aria-label="Back"]`)
	b.wait(`location.pathname === "/title/tt0113277"`)
	b.eval(`history.length === ` + strconv.Itoa(length))

	// Back to where the page was scrolled.
	b.open("/")
	b.wait(`!!document.querySelector('a[href^="/title/"]')`)
	b.eval(`(document.body.style.minHeight = "5000px", true)`)
	b.eval(`(window.scrollTo(0, 1200), window.scrollY === 1200)`)
	b.eval(`(document.querySelector('a[href^="/title/"]').click(), true)`)
	b.wait(`location.pathname.startsWith("/title/") && window.scrollY === 0`)
	b.eval(`(history.back(), true)`)
	b.wait(`location.pathname === "/" && Math.abs(window.scrollY - 1200) < 2`)

	// Every page but home has Back in the top bar; with nothing behind
	// it goes to the page above.
	b.eval(`!document.querySelector('[data-back]')`)
	b.eval(`(document.querySelector('a[href^="/title/"]').click(), true)`)
	b.wait(`location.pathname.startsWith("/title/") && !!document.querySelector('[data-back]')`)
	b.click(`[data-back]`)
	b.wait(`location.pathname === "/" && Math.abs(window.scrollY - 1200) < 2`)
	b.open("/journeys/director")
	b.wait(`!!document.querySelector('[data-back]')`)
	length = evalAs[int](b, `history.length`)
	b.click(`[data-back]`)
	b.wait(`location.pathname === "/journeys"`)
	b.eval(`history.length === ` + strconv.Itoa(length))

	p := s.browser(phone)
	p.as("Dana")
	p.open("/title/tt0113277")
	p.wait(`!!document.querySelector('[data-back]')`)
	p.noHorizontalScroll()
}
