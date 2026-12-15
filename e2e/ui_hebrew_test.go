package e2e

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// hebrewEnv: Heat in the library, metadata in Hebrew (the default) and
// English, and an interface in English (the default) and Hebrew.
func hebrewEnv(t *testing.T) *server {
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

// TestAPIUILanguage: the config's interface languages, and a profile's
// choice among them.
func TestAPIUILanguage(t *testing.T) {
	s := hebrewEnv(t)
	var langs struct {
		UI        []string `json:"ui"`
		DefaultUI string   `json:"default_ui"`
	}
	s.get("/api/languages", guest, http.StatusOK, &langs)
	if strings.Join(langs.UI, ",") != "en,he" || langs.DefaultUI != "en" {
		t.Errorf("languages: %+v", langs)
	}
	dana := s.newProfile("Dana")
	path := "/api/profiles/" + strconv.FormatInt(dana, 10) + "/ui-language"
	var p struct {
		UILang       string `json:"ui_lang"`
		MetadataLang string `json:"metadata_lang"`
	}
	if code := s.do(http.MethodPut, path, dana, map[string]string{"language": "he"}, &p); code != http.StatusOK || p.UILang != "he" || p.MetadataLang != "" {
		t.Errorf("set Hebrew: %d %+v", code, p)
	}
	if code := s.do(http.MethodPut, path, dana, map[string]string{"language": "fr"}, nil); code != http.StatusBadRequest {
		t.Errorf("French: %d", code)
	}
}

// TestUIHebrewInterface: the top bar's language menu turns the interface
// Hebrew, laid out right to left, and the titles' language apart from it;
// the player's timeline stays left to right; a new page load keeps it;
// profile settings set the interface's language too.
func TestUIHebrewInterface(t *testing.T) {
	s := hebrewEnv(t)
	b := s.browser(desktop)
	b.as("Guest")
	b.open("/")
	b.wait(`document.documentElement.dir === "ltr" && document.querySelector("nav a")?.textContent === "Home"`)
	b.click(`button.lang`)
	b.click(`[data-ui="he"]`)
	b.wait(`document.documentElement.dir === "rtl" && document.documentElement.lang === "he"`)
	b.wait(`document.querySelector("nav a")?.textContent === "בית"`)
	b.wait(`getComputedStyle(document.querySelector("header")).direction === "rtl"`)

	b.open("/title/tt0113277") // a new page load: still Hebrew
	b.wait(`document.documentElement.dir === "rtl" && document.querySelector("h1")?.textContent === "היט"`)
	b.see("פרטים טכניים")
	b.click(`details.geek summary`)
	b.see("דגימת צבע")
	// Titles in English, the interface still Hebrew.
	b.click(`button.lang`)
	b.click(`[data-meta="en"]`)
	b.wait(`document.querySelector("h1")?.textContent === "Heat" && document.documentElement.dir === "rtl"`)
	// An English name lines up with the Hebrew around it, on the right.
	b.wait(`(() => {
		const h = document.querySelector('h1[dir="auto"]');
		if (!h) return false;
		const r = document.createRange();
		r.selectNodeContents(h);
		return Math.abs(r.getBoundingClientRect().right - h.getBoundingClientRect().right) < 2;
	})()`)

	b.open("/watch/tt0113277")
	b.wait(`!!document.querySelector(".timeline")`)
	b.wait(`getComputedStyle(document.querySelector(".timeline")).direction === "ltr"`)
	b.see("שמע וכתוביות")

	// Profile settings: the interface back to English, the titles stay Hebrew.
	b.open("/profiles")
	b.clickText("ניהול פרופילים")
	b.click(`button.prof.managing`)
	b.wait(`!!document.querySelector('select[name="ui-lang"]')`)
	b.set(`select[name="ui-lang"]`, "en")
	b.clickText("שמירה")
	b.wait(`document.documentElement.dir === "ltr"`)
	b.see("Manage profiles")
	b.open("/title/tt0113277")
	b.wait(`document.querySelector("h1")?.textContent === "Heat" && document.documentElement.lang === "en"`)
}
