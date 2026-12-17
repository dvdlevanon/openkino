package e2e

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dvdlevanon/openkino/internal/brain/shelf"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/outside"
)

// cloneHeatTMDB is cloneHeat with the film's TMDB id, as ingest records it.
func (e *env) cloneHeatTMDB(id string, tmdb int64, title string, year int) {
	e.t.Helper()
	e.cloneHeat(id, title, year)
	path := e.Path("library", "movies", strings.ToLower(strings.ReplaceAll(title, " ", "-"))+"-"+id, "meta.json")
	m, err := meta.LoadAs[*meta.Movie](path)
	if err != nil {
		e.t.Fatal(err)
	}
	m.IDs.TMDB = tmdb
	if _, err := meta.Save(path, m); err != nil {
		e.t.Fatal(err)
	}
}

// shelvesEnv is the library with Thief and Collateral beside Heat: Michael
// Mann directed three of its films, so he has a shelf.
func shelvesEnv(t *testing.T) *env {
	t.Helper()
	e := libraryEnv(t)
	e.cloneHeatTMDB("tt0083190", 11524, "Thief", 1981)
	e.cloneHeatTMDB("tt0369339", 1538, "Collateral", 2004)
	return e
}

type shelvesReport struct {
	People        int      `json:"people"`
	Filmographies int      `json:"filmographies"`
	Cards         int      `json:"cards"`
	Missing       int      `json:"missing"`
	Problems      []string `json:"problems"`
}

func (e *env) shelves(args ...string) shelvesReport {
	e.t.Helper()
	r := e.Run(append([]string{"shelves", "--json"}, args...)...)
	if r.Code != 0 {
		e.t.Fatalf("shelves: %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	var rep shelvesReport
	if err := json.Unmarshal([]byte(r.Stdout), &rep); err != nil {
		e.t.Fatalf("shelves: %v\n%s", err, r.Stdout)
	}
	return rep
}

// TestShelvesFetch: shelves fetches the filmography of a director with a
// shelf and a card for each film the shelf lacks: released, known enough,
// directed (not produced). A second run fetches nothing; a filmography 90
// days old is fetched again; gc trashes a card once its film is placed.
func TestShelvesFetch(t *testing.T) {
	e := shelvesEnv(t)
	before := e.requests()
	if rep := e.shelves("--dry-run"); rep.People != 3 || rep.Filmographies != 3 || e.requests() != before {
		t.Fatalf("dry run: %+v, %d requests", rep, e.requests()-before)
	}
	rep := e.shelves()
	// Of Mann's films only The Insider is missing: The Jericho Mile is too
	// little known, Heat 2 is not out, the documentary is unknown, and he
	// only produced The Aviator. Pacino and De Niro lead three of the
	// library's films, so theirs are fetched too: The Insider is Pacino's
	// as well, and the films they are billed past third in are left out.
	if rep.People != 3 || rep.Filmographies != 3 || rep.Cards != 1 || rep.Missing != 1 || len(rep.Problems) > 0 {
		t.Fatalf("shelves: %+v", rep)
	}
	var fg outside.Filmography
	if err := outside.Load(e.Path("people", "nm0000520", outside.FilmographyFile), &fg); err != nil {
		t.Fatal(err)
	}
	if len(fg.Films) != 8 {
		t.Errorf("filmography: %d films", len(fg.Films))
	}
	var card outside.Card
	if err := outside.Load(e.Path("missing", "tt0140352", outside.CardFile), &card); err != nil {
		t.Fatal(err)
	}
	if card.Title != "The Insider" || card.Year != 1999 || card.IDs.TMDB != 9008 || card.Poster != "poster.jpg" || card.RuntimeMin != 157 {
		t.Errorf("card: %+v", card)
	}
	if !e.Exists("missing", "tt0140352", "img", "poster-200.jpg") {
		t.Error("the card's poster has no resized copies")
	}

	before = e.requests()
	if rep := e.shelves(); rep.Filmographies != 0 || rep.Cards != 0 || rep.Missing != 1 || e.requests() != before {
		t.Errorf("second run: %+v, %d requests", rep, e.requests()-before)
	}
	if r := e.Run("build"); r.Code != 0 || strings.Contains(r.Stdout, "problem") {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}

	// 91 days later the filmography is fetched again; the card stays.
	fg.Fetched = fg.Fetched.Add(-91 * 24 * time.Hour)
	if err := outside.Save(e.Path("people", "nm0000520", outside.FilmographyFile), &fg); err != nil {
		t.Fatal(err)
	}
	before = e.requests()
	if rep := e.shelves(); rep.Filmographies != 1 || rep.Cards != 0 || e.requests() != before+1 {
		t.Errorf("stale: %+v, %d requests", rep, e.requests()-before)
	}

	// The Insider comes in: the shelf lacks nothing, and gc trashes the card.
	e.cloneHeatTMDB("tt0140352", 9008, "The Insider", 1999)
	if rep := e.shelves(); rep.Missing != 0 {
		t.Errorf("after placing: %+v", rep)
	}
	r := e.Run("gc", "--dry-run")
	if !strings.Contains(r.Stdout, filepath.Join("missing", "tt0140352")+": a missing title's card; the title is in the library now") {
		t.Errorf("gc: %s%s", r.Stdout, r.Stderr)
	}
}

type shelfCardJSON struct {
	ID       string              `json:"id"`
	Kind     string              `json:"kind"`
	Label    string              `json:"label"`
	Photo    map[string]string   `json:"photo"`
	Posters  []map[string]string `json:"posters"`
	Have     int                 `json:"have"`
	Want     int                 `json:"want"`
	Unwanted int                 `json:"unwanted"`
	Stars    int                 `json:"stars"`
	Gold     bool                `json:"gold"`
	Complete bool                `json:"complete"`
	Args     map[string]string   `json:"args"`
}

type missingJSON struct {
	ID     string            `json:"id"`
	TMDBID int64             `json:"tmdb_id"`
	IMDbID string            `json:"imdb_id"`
	Title  string            `json:"title"`
	Year   int               `json:"year"`
	Poster map[string]string `json:"poster"`
}

type shelfDetailJSON struct {
	shelfCardJSON
	Items []struct {
		Owned    bool         `json:"owned"`
		Unwanted bool         `json:"unwanted"`
		Title    *summaryJSON `json:"title"`
		Missing  *missingJSON `json:"missing"`
	} `json:"items"`
	Person *struct {
		Bio   string         `json:"bio"`
		Roles map[string]int `json:"roles"`
	} `json:"person"`
}

type shelvesJSON struct {
	Kinds []struct {
		Kind     string `json:"kind"`
		Count    int    `json:"count"`
		Complete int    `json:"complete"`
	} `json:"kinds"`
	Complete int             `json:"complete"`
	Shelves  []shelfCardJSON `json:"shelves"`
}

// TestAPIShelves: Mann's shelf, 3 of 4 with The Insider missing (its card
// and poster); the shopping list; "don't want" completes the shelf for
// everyone, "want again" takes it back; placing the film completes it.
func TestAPIShelves(t *testing.T) {
	e := shelvesEnv(t)
	e.shelves()
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s := e.serve()
	dana, noa := s.newProfile("Dana"), s.newProfile("Noa")

	var all shelvesJSON
	s.get("/api/shelves", dana, http.StatusOK, &all)
	// Mann's, and Pacino's and De Niro's (they lead three of its films).
	if len(all.Shelves) != 3 || len(all.Kinds) != 2 || all.Kinds[0].Kind != "director" || all.Kinds[0].Count != 1 ||
		all.Kinds[1].Kind != "actor" || all.Kinds[1].Count != 2 || all.Complete != 1 {
		t.Fatalf("shelves: %+v", all)
	}
	s.get("/api/shelves?kind=director", dana, http.StatusOK, &all)
	c := all.Shelves[0]
	if c.ID != "director-nm0000520" || c.Label != "Michael Mann" || c.Have != 3 || c.Want != 1 || c.Stars != 2 || c.Complete || len(c.Posters) != 3 {
		t.Errorf("Mann: %+v", c)
	}

	var d shelfDetailJSON
	s.get("/api/shelves/director-nm0000520", dana, http.StatusOK, &d)
	var order []string
	for _, it := range d.Items {
		switch {
		case it.Owned && it.Title != nil:
			order = append(order, it.Title.ID)
		case it.Missing != nil:
			order = append(order, "missing:"+it.Missing.ID)
		}
	}
	if strings.Join(order, " ") != "tt0083190 tt0113277 missing:tt0140352 tt0369339" {
		t.Fatalf("items: %v", order)
	}
	// Who the shelf is about: the bio, and their titles in the library by role.
	if d.Person == nil || !strings.HasPrefix(d.Person.Bio, "Michael Kenneth Mann") || d.Person.Roles["director"] != 3 {
		t.Errorf("Mann: %+v", d.Person)
	}
	ins := d.Items[2].Missing
	if ins.Title != "The Insider" || ins.Year != 1999 || ins.TMDBID != 9008 || ins.Poster["200"] == "" {
		t.Errorf("The Insider: %+v", ins)
	}
	resp, err := http.Get(s.URL + ins.Poster["200"]) //nolint:noctx // a test
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("poster: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	s.get("/api/shelves/director-nm0000000", dana, http.StatusNotFound, nil)

	// Pacino's: his lead roles, The Insider missing; Ocean's Thirteen,
	// where he is billed seventh, is not on it. De Niro's is complete.
	s.get("/api/shelves/actor-nm0000199", dana, http.StatusOK, &d)
	order = nil
	for _, it := range d.Items {
		if it.Owned && it.Title != nil {
			order = append(order, it.Title.ID)
		} else if it.Missing != nil {
			order = append(order, "missing:"+it.Missing.ID)
		}
	}
	if d.Label != "Al Pacino" || d.Have != 3 || d.Want != 1 || strings.Join(order, " ") != "tt0083190 tt0113277 missing:tt0140352 tt0369339" {
		t.Errorf("Pacino: %+v %v", d.shelfCardJSON, order)
	}
	s.get("/api/shelves?kind=actor&stars=complete", dana, http.StatusOK, &all)
	if len(all.Shelves) != 1 || all.Shelves[0].ID != "actor-nm0000134" {
		t.Errorf("complete actors: %+v", all.Shelves)
	}

	var list struct {
		Missing []struct {
			Title    missingJSON `json:"title"`
			Priority float64     `json:"priority"`
			Shelves  []struct {
				ID    string `json:"id"`
				Label string `json:"label"`
			} `json:"shelves"`
		} `json:"missing"`
	}
	s.get("/api/shelves/missing", dana, http.StatusOK, &list)
	if len(list.Missing) != 1 || list.Missing[0].Title.ID != "tt0140352" || list.Missing[0].Priority <= 0 ||
		len(list.Missing[0].Shelves) != 2 || list.Missing[0].Shelves[0].Label+list.Missing[0].Shelves[1].Label != "Al PacinoMichael Mann" {
		t.Errorf("shopping list: %+v", list)
	}

	// Exported as text, a name per line: the whole list, and Mann's shelf.
	for _, path := range []string{"/api/shelves/missing.txt?lang=en", "/api/shelves/missing.txt?lang=en&shelf=director-nm0000520"} {
		var text string
		s.get(path, dana, http.StatusOK, &text)
		if text != "The Insider (1999)\n" {
			t.Errorf("%s: %q", path, text)
		}
	}
	s.get("/api/shelves/missing.txt?shelf=director-nm0000000", dana, http.StatusNotFound, nil)

	// Dana does not want it: complete for Noa too.
	if code := s.do(http.MethodPut, "/api/unwanted/tt0140352", dana, nil, nil); code != http.StatusNoContent {
		t.Fatalf("unwanted: %d", code)
	}
	s.get("/api/shelves?kind=director&stars=complete", noa, http.StatusOK, &all)
	if len(all.Shelves) != 1 || !all.Shelves[0].Complete || all.Shelves[0].Stars != 3 || all.Shelves[0].Unwanted != 1 || all.Complete != 3 {
		t.Errorf("unwanted: %+v", all)
	}
	s.get("/api/shelves/director-nm0000520", noa, http.StatusOK, &d)
	if !d.Items[2].Unwanted || d.Items[2].Missing == nil {
		t.Errorf("unwanted item: %+v", d.Items[2])
	}
	s.get("/api/shelves/missing", noa, http.StatusOK, &list)
	if len(list.Missing) != 0 {
		t.Errorf("shopping list with it unwanted: %+v", list)
	}
	var text string
	s.get("/api/shelves/missing.txt", noa, http.StatusOK, &text)
	if text != "" {
		t.Errorf("text with it unwanted: %q", text)
	}
	if code := s.do(http.MethodDelete, "/api/unwanted/tt0140352", noa, nil, nil); code != http.StatusNoContent {
		t.Fatalf("want again: %d", code)
	}
	s.get("/api/shelves?kind=director&stars=complete", dana, http.StatusOK, &all)
	if len(all.Shelves) != 0 {
		t.Errorf("wanted again, still complete: %+v", all)
	}

	// The Insider is placed: 4 of 4.
	e.cloneHeatTMDB("tt0140352", 9008, "The Insider", 1999)
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s.get("/api/shelves?kind=director", dana, http.StatusOK, &all)
	if c := all.Shelves[0]; c.Have != 4 || c.Want != 0 || c.Stars != 3 || !c.Complete {
		t.Errorf("after placing: %+v", c)
	}
}

// TestUIShelves: Shelves in the navigation; Mann's card (2 stars, 3 of
// 4); his shelf with The Insider greyed; its details and "Don't want"
// complete the shelf (3 stars), "Want again" from the fold takes it back;
// the shopping list says it completes Mann. On a phone, the tab bar.
func TestUIShelves(t *testing.T) {
	e := shelvesEnv(t)
	e.shelves()
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s := e.serve()
	s.newProfile("Dana")
	b := s.browser(desktop)
	b.as("Dana")
	b.click(`nav.sections a[href="/shelves"]`)
	b.wait(`location.pathname === "/shelves"`)
	b.wait(`document.querySelector('[data-shelf="director-nm0000520"] [data-stars]')?.dataset.stars === "2"`)
	b.see("Michael Mann")
	b.see("3 of 4")
	b.shot("shelves")
	b.click(`[data-shelf="director-nm0000520"]`)
	b.wait(`location.pathname === "/shelf/director-nm0000520"`)
	b.wait(`document.querySelectorAll('[data-owned]').length === 3 && !!document.querySelector('[data-missing="tt0140352"]')`)
	b.see("Films directed by Michael Mann")
	// Who he is: his roles, his bio, and his page.
	b.wait(`/^Michael Kenneth Mann/.test(document.querySelector('[data-who] .bio')?.textContent || "")`)
	b.see("Director of 3 titles here")

	// A missing film's copy button: its name and year on the clipboard.
	b.eval(`(window.scrollTo(0, document.documentElement.scrollHeight), true)`)
	b.click(`[data-copy-name="tt0140352"]`)
	b.wait(`document.querySelector('[data-copy-name="tt0140352"]').textContent.includes("✓")`)
	b.shot("copy-name")
	// Its details open over the page, in view; Escape closes them.
	b.click(`[data-missing="tt0140352"]`)
	b.wait(`(() => { const r = document.querySelector('[data-details="tt0140352"]')?.getBoundingClientRect(); return !!r && r.top >= 0 && r.bottom <= innerHeight; })()`)
	b.run("escape", chromedp.KeyEvent("\x1b"))
	b.wait(`!document.querySelector('[data-details]')`)
	b.click(`[data-missing="tt0140352"]`)
	b.wait(`!!document.querySelector('[data-details="tt0140352"]')`)
	b.see("A research chemist")
	b.shot("shelf")
	b.clickText("Don't want")
	b.wait(`document.querySelector('h1 + p + p [data-stars], .state [data-stars]')?.dataset.stars === "3" && !document.querySelector('[data-missing]')`)
	b.see("Not wanted (1)")
	b.click(`.fold summary`)
	b.clickText("Want again")
	b.wait(`!!document.querySelector('[data-missing="tt0140352"]') && document.querySelector('.state [data-stars]').dataset.stars === "2"`)
	// Export: the missing films' names as a text file, a name per line.
	b.catchDownloads()
	b.wait(`!!document.querySelector('.namesrow [data-copy-names="en"]')`) // the row is back, in place
	b.eval(`(window.scrollTo(0, 0), true)`)                                // not under the sticky top bar
	b.click(`.namesrow [data-export]`)
	b.wait(`window.__saved === "Michael Mann - missing.txt|The Insider (1999)\n"`)
	// Or copied, the names in a metadata language.
	b.click(`.namesrow [data-copy-names="en"]`)
	b.wait(`document.querySelector('.namesrow [data-copy-names="en"]').textContent.includes("Copied")`)

	b.open("/shelves?tab=missing")
	b.wait(`!!document.querySelector('[data-want="tt0140352"]')`)
	b.see("Completes Michael Mann")
	b.catchDownloads()
	b.see("Copy English names")
	b.click(`.listhead [data-export]`)
	b.wait(`window.__saved === "missing-movies.txt|The Insider (1999)\n"`)
	b.shot("list")

	p := s.browser(phone)
	p.as("Dana")
	p.click(`.tabbar a[href="/shelves"]`)
	p.wait(`!!document.querySelector('[data-shelf="director-nm0000520"]')`)
	p.shot("phone")
}

type shelvesListsReport struct {
	shelvesReport
	Lists int `json:"lists"`
}

// TestShelvesLists: shelves makes IMDb lists from the datasets (a tiny
// one here) and curated lists from Wikidata (recorded answers), monthly;
// a list with a library title is a shelf, its missing films get cards
// (The Godfather, found on TMDB by its IMDb id; The Shawshank Redemption
// is not, and is not looked up again for 30 days). The top list is in
// weighted-rating order, a genre's list names its genre, a curated list
// keeps only titles IMDb's ratings know.
func TestShelvesLists(t *testing.T) {
	e := shelvesEnv(t)
	e.useLists()
	r := e.Run("shelves", "--json")
	var rep shelvesListsReport
	if err := json.Unmarshal([]byte(r.Stdout), &rep); err != nil || r.Code != 0 {
		t.Fatalf("shelves: %v %s%s", err, r.Stdout, r.Stderr)
	}
	// Lists: top 250, top series, the 1970s, 1980s, 1990s, 2000s; action,
	// crime, thriller; Best Picture, its nominees, Criterion. Cards: The
	// Insider (Mann's) and The Godfather; Shawshank has none.
	if rep.Lists != 12 || rep.Cards != 2 || rep.Missing != 3 || len(rep.Problems) > 0 {
		t.Fatalf("shelves: %+v", rep)
	}
	// It says how it goes, on stderr (ingest.sh shows it).
	for _, want := range []string{"shelves: filmographies: 3 of 3 people checked, 3 fetched", "shelves: lists: asking for awards and collections",
		"shelves: lists: downloading IMDb's ratings", "shelves: lists: 12 made", "shelves: cards: up to 4 missing titles have none yet", "shelves: cards: 4 of 4, 2 made"} {
		if !strings.Contains(r.Stderr, want) {
			t.Errorf("progress lacks %q:\n%s", want, r.Stderr)
		}
	}
	for _, f := range []string{"imdb-top-250.json", "imdb-top-series.json", "imdb-1970s.json", "imdb-1990s.json",
		"imdb-genre-crime.json", "oscar-best-picture.json", "oscar-nominees.json", "criterion.json"} {
		if !e.Exists("lists", f) {
			t.Errorf("no lists/%s", f)
		}
	}
	// Wikidata had none of the fixtures' titles for the other lists.
	if e.Exists("lists", "palme-dor.json") || e.Exists("lists", "imdb-genre-horror.json") {
		t.Error("an empty list was made")
	}
	var nominees outside.ListFile
	if err := outside.Load(e.Path("lists", "oscar-nominees.json"), &nominees); err != nil || !nominees.Curated || len(nominees.Entries) != 3 ||
		nominees.Entries[0].IMDb != "tt0140352" || nominees.Entries[2].IMDb != "tt0068646" || nominees.Entries[2].Title != "The Godfather" {
		t.Errorf("nominees, newest first: %+v %v", nominees, err)
	}
	if !e.Exists("missing", "tt0068646", "card.json") || e.Exists("missing", "tt0111161") {
		t.Error("cards: want The Godfather's, not Shawshank's")
	}
	tmdb, imdb, wiki := e.requests(), len(e.IMDb.Requests()), len(e.Wiki.Requests())
	if rep := e.shelves(); rep.Cards != 0 || rep.Missing != 3 || e.requests() != tmdb || len(e.IMDb.Requests()) != imdb || len(e.Wiki.Requests()) != wiki {
		t.Errorf("second run: %+v, %d TMDB, %d IMDb and %d Wikidata requests", rep, e.requests()-tmdb, len(e.IMDb.Requests())-imdb, len(e.Wiki.Requests())-wiki)
	}
	if r := e.Run("gc", "--dry-run"); strings.Contains(r.Stdout, "missing") {
		t.Errorf("gc trashes cards a list wants: %s", r.Stdout)
	}

	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s := e.serve()
	dana := s.newProfile("Dana")
	var all shelvesJSON
	s.get("/api/shelves?kind=list", dana, http.StatusOK, &all)
	got := map[string]shelfCardJSON{}
	for _, c := range all.Shelves {
		got[c.ID] = c
	}
	// The 1970s list, Best Picture and its nominees have no library
	// title: no shelf.
	if c := got["list-criterion"]; c.Stars != 3 || c.Have != 1 || c.Args["list"] != "criterion" {
		t.Errorf("Criterion: %+v", c)
	}
	// A list's cover is drawn from all its films, missing ones too (The
	// Godfather's card poster), not only the owned ones.
	if top := got["list-imdb-top-250"]; !slices.ContainsFunc(top.Posters, func(p map[string]string) bool { return strings.Contains(p["200"], "tt0068646") }) {
		t.Errorf("top 250's cover lacks The Godfather: %v", top.Posters)
	}
	if c := got["list-imdb-genre-crime"]; c.Have != 3 || c.Want != 1 || c.Args["list"] != "genre" || c.Args["genre"] != "crime" {
		t.Errorf("crime: %+v", c)
	}
	if len(got) != 9 || got["list-imdb-top-series"].Stars != 3 || got["list-imdb-1980s"].Stars != 3 || got["list-imdb-1990s"].Have != 1 ||
		got["list-imdb-top-250"].Have != 3 || got["list-imdb-top-250"].Want != 3 || got["list-imdb-top-250"].Stars != 2 {
		t.Fatalf("list shelves: %+v", got)
	}
	var d shelfDetailJSON
	s.get("/api/shelves/list-imdb-top-250", dana, http.StatusOK, &d)
	var order []string
	for _, it := range d.Items {
		if it.Title != nil {
			order = append(order, it.Title.ID)
		} else {
			order = append(order, it.Missing.ID)
		}
	}
	if strings.Join(order, " ") != "tt0111161 tt0068646 tt0113277 tt0140352 tt0083190 tt0369339" {
		t.Errorf("top 250 order: %v", order)
	}
	if gf := d.Items[1].Missing; gf == nil || gf.Title != "The Godfather" || gf.Year != 1972 || gf.Poster["200"] == "" || gf.TMDBID != 238 {
		t.Errorf("The Godfather: %+v", gf)
	}
	if sh := d.Items[0].Missing; sh == nil || sh.Title != "The Shawshank Redemption" || sh.Year != 1994 || sh.Poster != nil {
		t.Errorf("Shawshank: %+v", sh)
	}

	// In the browser a list wears its own cover (its sign and name), not
	// one of its films' posters; its page says what it is and links to
	// where it comes from.
	b := s.browser(desktop)
	b.as("Dana")
	b.open("/shelves?tab=list")
	b.wait(`!!document.querySelector('[data-shelf="list-criterion"] [data-cover="disc"]') && !!document.querySelector('[data-shelf="list-imdb-top-250"] [data-cover="star"]')`)
	b.wait(`!document.querySelector('[data-shelf^="list-"] .collage')`)
	b.see("The Criterion Collection")
	b.shot("lists")
	b.click(`[data-shelf="list-criterion"]`)
	b.wait(`!!document.querySelector('[data-about="criterion"]')`)
	b.see("spine number")
	b.wait(`document.querySelector('[data-about] a[data-source="wikipedia"]')?.href === "https://en.wikipedia.org/wiki/The_Criterion_Collection" && document.querySelector('[data-about] a[data-source="wikipedia"]').target === "_blank"`)
	b.open("/shelf/list-imdb-genre-crime")
	b.wait(`!!document.querySelector('[data-about="genre"]') && document.querySelector('[data-about] a[data-source="imdb"]')?.href.includes("genres=crime")`)
	b.see("Best of Crime")
	b.shot("list")

	// Lists made by older rules are made again at once (an upgrade that
	// fixes how they are made needs no command).
	var old outside.ListFile
	if err := outside.Load(e.Path("lists", "imdb-1990s.json"), &old); err != nil || old.Rules != shelf.ListRules {
		t.Fatalf("1990s: rules %d, %v", old.Rules, err)
	}
	old.Rules = 1
	if err := outside.Save(e.Path("lists", "imdb-1990s.json"), old); err != nil {
		t.Fatal(err)
	}
	imdb = len(e.IMDb.Requests())
	if rep := e.shelves(); len(e.IMDb.Requests()) != imdb+2 {
		t.Errorf("older rules: %+v, %d IMDb requests", rep, len(e.IMDb.Requests())-imdb)
	}

	// A month on, the lists are made again from fresh ratings.
	files, _ := filepath.Glob(e.Path("lists", "*.json"))
	for _, f := range files {
		f = filepath.Base(f)
		var l outside.ListFile
		if err := outside.Load(e.Path("lists", f), &l); err != nil {
			t.Fatal(err)
		}
		l.Made = l.Made.Add(-31 * 24 * time.Hour)
		if err := outside.Save(e.Path("lists", f), l); err != nil {
			t.Fatal(err)
		}
	}
	imdb, wiki = len(e.IMDb.Requests()), len(e.Wiki.Requests())
	r = e.Run("shelves", "--json")
	if err := json.Unmarshal([]byte(r.Stdout), &rep); err != nil || rep.Lists != 12 || len(e.IMDb.Requests()) != imdb+2 || len(e.Wiki.Requests()) != wiki+9 {
		t.Errorf("a month on: %+v, %d IMDb and %d Wikidata requests", rep, len(e.IMDb.Requests())-imdb, len(e.Wiki.Requests())-wiki)
	}
}

// catchDownloads keeps the page's next download in window.__saved, as
// "name|text", instead of saving it (until the page is loaded again).
func (b *browser) catchDownloads() {
	b.t.Helper()
	b.eval(`(HTMLAnchorElement.prototype.click = function () {
		const name = this.download;
		fetch(this.href).then((r) => r.text()).then((x) => { window.__saved = name + "|" + x; });
	}, true)`)
}
