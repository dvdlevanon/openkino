package e2e

import (
	"net/http"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
)

type bioPersonJSON struct {
	Name      string `json:"name"`
	Bio       string `json:"bio"`
	BioSource string `json:"bio_source"`
}

// TestBios: `bios` gives people the bios TMDB lacks in a metadata
// language from their Wikipedia article (Michael Mann in Hebrew), with
// its link, and never replaces TMDB's; build carries the source to the
// API and the person page links it. A second run asks nothing (the fake
// fails the test on any request it has no answer for).
func TestBios(t *testing.T) {
	e := libraryEnv(t)
	e.useWiki()
	e.WriteConfig(strings.Replace(e.Config(), "metadata: [en]", "metadata: [en, he]", 1))

	if dry := e.step(0, "bios", "--dry-run"); dry.Counts["skipped"] == 0 || len(e.Wiki.Requests()) != 0 {
		t.Fatalf("dry run: %+v (%d requests)", dry, len(e.Wiki.Requests()))
	}
	r := e.Run("bios")
	if r.Code != 0 || !strings.Contains(r.Stdout, "got a bio in he") {
		t.Fatalf("bios: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	mann, err := meta.LoadAs[*meta.Person](e.Path("people", "nm0000520", "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(mann.Bio["he"], "מייקל קנת מאן") || !strings.HasPrefix(mann.BioSource["he"], "https://he.wikipedia.org/wiki/") ||
		!strings.HasPrefix(mann.Bio["en"], "Michael Kenneth Mann") || mann.BioSource["en"] != "" {
		t.Errorf("Mann: bios %q, sources %v", mann.Bio, mann.BioSource)
	}
	asked := len(e.Wiki.Requests())
	if r := e.Run("bios"); r.Code != 0 || strings.Contains(r.Stdout, "got a bio") || len(e.Wiki.Requests()) != asked {
		t.Errorf("second run: %d requests\n%s%s", len(e.Wiki.Requests())-asked, r.Stdout, r.Stderr)
	}
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}

	s := e.serve()
	dana := s.newProfile("Dana")
	var p bioPersonJSON
	s.get("/api/people/nm0000520", dana, http.StatusOK, &p)
	if !strings.HasPrefix(p.Bio, "Michael Kenneth Mann") || p.BioSource != "" {
		t.Errorf("Mann in English: %+v", p)
	}
	if code := s.do(http.MethodPut, "/api/profiles/"+itoa(int(dana))+"/metadata-language", dana, map[string]string{"language": "he"}, nil); code != http.StatusOK {
		t.Fatalf("metadata language: %d", code)
	}
	p = bioPersonJSON{}
	s.get("/api/people/nm0000520", dana, http.StatusOK, &p)
	if !strings.HasPrefix(p.Bio, "מייקל קנת מאן") || p.BioSource != mann.BioSource["he"] {
		t.Errorf("Mann in Hebrew: %+v", p)
	}

	b := s.browser(desktop)
	b.as("Dana")
	b.open("/person/nm0000520")
	b.wait(`document.querySelector('[data-bio-source]')?.href === ` + jsString(mann.BioSource["he"]))
	b.shot("person")
}
