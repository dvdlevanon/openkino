package e2e

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	if rep := e.shelves("--dry-run"); rep.People != 1 || rep.Filmographies != 1 || e.requests() != before {
		t.Fatalf("dry run: %+v, %d requests", rep, e.requests()-before)
	}
	rep := e.shelves()
	// Of Mann's films only The Insider is missing: The Jericho Mile is too
	// little known, Heat 2 is not out, the documentary is unknown, and he
	// only produced The Aviator.
	if rep.People != 1 || rep.Filmographies != 1 || rep.Cards != 1 || rep.Missing != 1 || len(rep.Problems) > 0 {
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
