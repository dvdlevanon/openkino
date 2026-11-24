package e2e

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

// TestMetadataLanguage: with Hebrew and English metadata, each profile
// sees titles, overviews, episode names, bios and posters in its own
// language (the default, Hebrew, unless it chose otherwise), falling back
// field by field; search finds a title by either name. Changing the
// language needs no rebuild.
func TestMetadataLanguage(t *testing.T) {
	e := newEnv(t)
	e.WriteConfig(strings.Replace(e.Config(), "metadata: [en]", "metadata: [en, he]\n  default_metadata: he", 1))
	e.addHeat()
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.step(0, "scan")
	e.runSteps("place")
	e.encodeAll()
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s := e.serve()

	var langs struct {
		Metadata        []string `json:"metadata"`
		DefaultMetadata string   `json:"default_metadata"`
	}
	s.get("/api/languages", guest, http.StatusOK, &langs)
	if strings.Join(langs.Metadata, ",") != "he,en" || langs.DefaultMetadata != "he" {
		t.Errorf("languages: %+v", langs)
	}

	type titleJSON struct {
		Title    string            `json:"title"`
		Overview string            `json:"overview"`
		Poster   map[string]string `json:"poster"`
	}
	type episodesJSON []struct {
		Title    string `json:"title"`
		Overview string `json:"overview"`
	}
	type personJSON struct {
		Bio string `json:"bio"`
	}
	look := func(profile int64) (titleJSON, titleJSON, episodesJSON, personJSON) {
		t.Helper()
		var heat, bb titleJSON
		var eps episodesJSON
		var deNiro personJSON
		s.get("/api/titles/tt0113277", profile, http.StatusOK, &heat)
		s.get("/api/titles/tt0903747", profile, http.StatusOK, &bb)
		s.get("/api/titles/tt0903747/seasons/1", profile, http.StatusOK, &eps)
		s.get("/api/people/nm0000134", profile, http.StatusOK, &deNiro)
		return heat, bb, eps, deNiro
	}

	// The default: Hebrew, and English where Hebrew has nothing (Breaking
	// Bad's overview).
	heat, bb, eps, deNiro := look(guest)
	if heat.Title != "היט" || !strings.HasPrefix(heat.Overview, "נגנב") || !strings.HasSuffix(heat.Poster["original"], "/poster.jpg") {
		t.Errorf("Heat in Hebrew: %+v", heat)
	}
	if bb.Title != "שובר שורות" || !strings.Contains(bb.Overview, "chemistry") {
		t.Errorf("Breaking Bad in Hebrew, overview in English: %+v", bb)
	}
	if len(eps) != 1 || eps[0].Title != "איש הסרטן" || !strings.HasPrefix(deNiro.Bio, "רוברט") {
		t.Errorf("episode %+v, bio %+v", eps, deNiro)
	}

	// Dana chooses English: everything follows at once, no build.
	dana := s.newProfile("Dana")
	var p struct {
		MetadataLang string `json:"metadata_lang"`
	}
	path := "/api/profiles/" + strconv.FormatInt(dana, 10) + "/metadata-language"
	if code := s.do(http.MethodPut, path, dana, map[string]string{"language": "en"}, &p); code != http.StatusOK || p.MetadataLang != "en" {
		t.Fatalf("set English: %d %+v", code, p)
	}
	heat, bb, eps, deNiro = look(dana)
	if heat.Title != "Heat" || !strings.HasPrefix(heat.Overview, "Obsessive") || !strings.HasSuffix(heat.Poster["original"], "/poster.en.jpg") {
		t.Errorf("Heat in English: %+v", heat)
	}
	if bb.Title != "Breaking Bad" || eps[0].Title != "Cancer Man" || strings.HasPrefix(deNiro.Bio, "רוברט") {
		t.Errorf("English: %+v %+v %+v", bb, eps, deNiro)
	}
	// Each size of each language's poster is served, as an image.
	heatHe, _, _, _ := look(guest)
	for _, poster := range []map[string]string{heat.Poster, heatHe.Poster} {
		for size, u := range poster {
			if resp, body := fetch(t, s.URL+u, nil); resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" || len(body) == 0 {
				t.Errorf("poster %s %s: %d %s", size, u, resp.StatusCode, resp.Header.Get("Content-Type"))
			}
		}
	}
	// The guest still sees Hebrew.
	if heat, _, _, _ := look(guest); heat.Title != "היט" {
		t.Errorf("the guest's Heat after Dana's change: %+v", heat)
	}

	// Search finds a title by its name in any language.
	var found struct {
		Titles []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"titles"`
	}
	s.get("/api/search?q="+"%D7%94%D7%99%D7%98", dana, http.StatusOK, &found) // היט
	if len(found.Titles) != 1 || found.Titles[0].Title != "Heat" {
		t.Errorf("search for the Hebrew name as Dana: %+v", found)
	}

	// Back to the default; a language the config does not fetch is refused.
	if code := s.do(http.MethodPut, path, dana, map[string]string{"language": ""}, nil); code != http.StatusOK {
		t.Errorf("back to the default: %d", code)
	}
	if heat, _, _, _ := look(dana); heat.Title != "היט" {
		t.Errorf("Dana back on the default: %+v", heat)
	}
	if code := s.do(http.MethodPut, path, dana, map[string]string{"language": "fr"}, nil); code != http.StatusBadRequest {
		t.Errorf("French: %d", code)
	}
}

// TestUILanguageSwitch: the top bar's language menu shows titles in the
// other language at once, and the choice stays with the profile.
func TestUILanguageSwitch(t *testing.T) {
	e := newEnv(t)
	e.WriteConfig(strings.Replace(e.Config(), "metadata: [en]", "metadata: [he, en]", 1))
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s := e.serve()
	b := s.browser(desktop)
	b.as("Guest")
	b.open("/title/tt0113277")
	b.wait(`document.querySelector("h1")?.textContent === "היט"`)
	b.wait(`getComputedStyle(document.querySelector("h1")).direction === "rtl"`)
	b.click(`button.lang`)
	b.wait(`!document.querySelector("[data-ui]") && !!document.querySelector('[data-meta="en"]')`) // one interface language: no such section
	b.click(`[data-meta="en"]`)
	b.wait(`document.querySelector("h1")?.textContent === "Heat"`)
	b.wait(`!document.querySelector(".menu")`)
	b.open("/title/tt0113277") // a new page load: the profile keeps English
	b.wait(`document.querySelector("h1")?.textContent === "Heat"`)
}
