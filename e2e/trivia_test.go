package e2e

import (
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type triviaJSON struct {
	Wanted   string `json:"wanted"`
	Language string `json:"language"`
	Facts    []struct {
		Kind     string  `json:"kind"`
		Value    string  `json:"value"`
		Year     int     `json:"year"`
		Amount   float64 `json:"amount"`
		Currency string  `json:"currency"`
	} `json:"facts"`
	Article *struct {
		Language string `json:"language"`
		Title    string `json:"title"`
		URL      string `json:"url"`
		Lead     string `json:"lead"`
		Sections []struct {
			Heading string `json:"heading"`
			Level   int    `json:"level"`
			Text    string `json:"text"`
		} `json:"sections"`
	} `json:"article"`
}

func (x triviaJSON) values(kind string) []string {
	var out []string
	for _, f := range x.Facts {
		if f.Kind == kind {
			out = append(out, f.Value)
		}
	}
	return out
}

func (x triviaJSON) headings() []string {
	var out []string
	for _, s := range x.Article.Sections {
		out = append(out, s.Heading)
	}
	return out
}

// Trivia: `trivia` fetches facts from Wikidata and the article from
// Wikipedia in each metadata language into meta.json; build carries them
// to catalog.db; the title page shows them in the profile's language. A
// second run asks nothing; a title Wikidata does not know waits.
func TestTrivia(t *testing.T) {
	e := libraryEnv(t)
	e.useWiki()
	e.WriteConfig(strings.Replace(e.Config(), "metadata: [en]", "metadata: [en, he]", 1))

	r := e.Run("trivia")
	if r.Code != 0 {
		t.Fatalf("trivia: %s%s", r.Stdout, r.Stderr)
	}
	for _, want := range []string{"tt0113277", "tt0903747", "trivia: added en, he"} {
		if !strings.Contains(r.Stdout, want) {
			t.Errorf("trivia output lacks %q:\n%s", want, r.Stdout)
		}
	}
	// Progress counts only the titles to look up, not those already done.
	if !regexp.MustCompile(`trivia: \d+ of \d+ titles to look up`).MatchString(r.Stderr) || !regexp.MustCompile(`trivia: (\d+) of (\d+) titles looked up\n`).MatchString(r.Stderr) {
		t.Errorf("progress:\n%s", r.Stderr)
	}
	doc, err := os.ReadFile(e.Path("library", "movies", "heat-1995-tt0113277", "meta.json"))
	if err != nil || !strings.Contains(string(doc), `"trivia"`) || !strings.Contains(string(doc), "L.A. Takedown") {
		t.Fatalf("meta.json: %v\n%s", err, doc)
	}
	// Again: nothing to ask (the fake fails the test on any request it
	// has no answer for, and says nothing is done).
	if r := e.Run("trivia"); r.Code != 0 || strings.Contains(r.Stdout, "added") || strings.Contains(r.Stderr, "to look up") {
		t.Errorf("second run: %s%s", r.Stdout, r.Stderr)
	}
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}

	s := e.serve()
	dana := s.newProfile("Dana")
	var x triviaJSON
	s.get("/api/titles/tt0113277/trivia", dana, 200, &x)
	if x.Wanted != "en" || x.Language != "en" || !slices.Equal(x.values("set-in"), []string{"Los Angeles"}) || !slices.Equal(x.values("based-on"), []string{"L.A. Takedown"}) {
		t.Errorf("Heat's facts: %+v", x)
	}
	var budget, box float64
	for _, f := range x.Facts {
		switch f.Kind {
		case "budget":
			budget = f.Amount
		case "box-office":
			box = f.Amount
		}
	}
	if budget != 60000000 || box != 187436818 { // the larger of the two box office figures
		t.Errorf("money: %v %v", budget, box)
	}
	a := x.Article
	if a == nil || a.Language != "en" || a.Title != "Heat (1995 film)" || a.URL != "https://en.wikipedia.org/wiki/Heat_(1995_film)" || !strings.HasPrefix(a.Lead, "Heat is a 1995") {
		t.Fatalf("Heat's article: %+v", a)
	}
	if h := x.headings(); slices.Contains(h, "Plot") || slices.Contains(h, "Cast") || !slices.Contains(h, "Development") || !slices.Contains(h, "Filming") {
		t.Errorf("sections: %q", h)
	}

	// In Hebrew: the facts' names in Hebrew, the Hebrew article (its plot,
	// cast and links left out).
	if code := s.do(http.MethodPut, "/api/profiles/"+itoa(int(dana))+"/metadata-language", dana, map[string]string{"language": "he"}, nil); code != 200 {
		t.Fatalf("metadata language: %d", code)
	}
	x = triviaJSON{}
	s.get("/api/titles/tt0113277/trivia", dana, 200, &x)
	if x.Wanted != "he" || x.Language != "he" || !slices.Equal(x.values("set-in"), []string{"לוס אנג'לס"}) || x.Article == nil || x.Article.Language != "he" || x.Article.Title != "היט" {
		t.Fatalf("Heat in Hebrew: %+v", x)
	}
	if h := x.headings(); !slices.Equal(h, []string{"מוזיקה"}) {
		t.Errorf("Hebrew sections: %q", h)
	}
	// Breaking Bad: awards, years.
	x = triviaJSON{}
	s.get("/api/titles/tt0903747/trivia", guest, 200, &x)
	if len(x.values("award")) == 0 || x.Facts[0].Year == 0 || x.Article == nil || x.Article.Title != "Breaking Bad" {
		t.Errorf("Breaking Bad: %+v", x)
	}
	for _, h := range x.headings() {
		if h == "Premise" || h == "Cast and characters" || h == "Main characters" {
			t.Errorf("Breaking Bad keeps %q", h)
		}
	}
	s.get("/api/titles/tt9999999/trivia", guest, 404, nil)

	// The page: facts, the lead, a section opened, the sources.
	b := s.browser(desktop)
	b.as("Guest")
	b.open("/title/tt0113277")
	b.see("Trivia & background")
	for _, text := range []string{"SET IN", "Los Angeles", "BASED ON", "L.A. Takedown", "$60M", "$187.4M", "Heat is a 1995", "Facts from Wikidata"} {
		b.see(text)
	}
	b.wait(`!document.querySelector('[data-section="Plot"]') && !!document.querySelector('[data-source=wikipedia][href="https://en.wikipedia.org/wiki/Heat_(1995_film)"]')`)
	b.click(`[data-section="Development"] summary`)
	b.wait(`document.querySelector('[data-section="Development"]').open`)
	b.shot("movie")
	b.open("/title/tt0903747")
	b.see("WON")
	b.wait(`!!document.querySelector('[data-fact=award]')`)
	b.shot("series")
}
