package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
)

type programmeRow struct {
	From   string            `json:"from"`
	Theme  string            `json:"theme"`
	Name   map[string]string `json:"name"`
	Titles []struct {
		ID string `json:"id"`
	} `json:"titles"`
}

type programmeReport struct {
	On     []programmeRow `json:"on"`
	Coming []programmeRow `json:"coming"`
}

// fillCatalog puts n films straight into catalog.db, from tt7000000+from.
func fillCatalog(t *testing.T, e *env, from, n int) {
	t.Helper()
	ctx := context.Background()
	cat, err := catalogsqlite.Open(ctx, e.Path("db", "catalog.db"), catalogsqlite.Options{InPlace: true})
	if err != nil {
		t.Fatal(err)
	}
	defer cat.Close()
	genres := [][]string{{"thriller", "crime"}, {"comedy"}, {"drama"}, {"action"}, {"romance", "comedy"}, {"family"}, {"war", "history"}, {"fantasy"}}
	plots := []string{"Two thieves plan a heist.", "A lawyer takes the case.", "A spy is betrayed.", "Nights in Manhattan.", "He wants revenge."}
	for i := from; i < from+n; i++ {
		id := fmt.Sprintf("tt%07d", 7000000+i)
		dir := "library/movies/" + id
		title := catalog.Title{ID: id, Kind: catalog.KindMovie, Slug: id, Title: "Film " + id, Year: 1940 + i%80, RuntimeMin: 80 + i%90, Overview: plots[i%len(plots)],
			Folder: dir, AddedAt: time.Unix(1_700_000_000, 0),
			Videos: []catalog.Video{{ID: id, File: dir + "/video.mp4", Duration: time.Hour, Width: 1920, Height: 1080, HDR: catalog.SDR, Container: "mp4", Codec: "av1"}}}
		for _, g := range genres[i%len(genres)] {
			title.Genres = append(title.Genres, catalog.Genre{ID: g, Name: g})
		}
		if err := cat.PutTitle(ctx, title); err != nil {
			t.Fatal(err)
		}
	}
}

// TestProgramme: programme.sh plans the simple mode's coming weeks and keeps
// them; run again, what is on stays, and films added since may come. A dry
// run keeps nothing, and ingest.sh plans too.
func TestProgramme(t *testing.T) {
	e := newEnv(t)
	e.installBinary()
	run := func(args ...string) programmeReport {
		t.Helper()
		r := runScript(t, e.Root, "programme.sh", "", append(args, "--json")...)
		var rep programmeReport
		if r.Code != 0 || json.Unmarshal([]byte(r.Stdout), &rep) != nil {
			t.Fatalf("programme.sh %v: exit %d\n%s%s", args, r.Code, r.Stdout, r.Stderr)
		}
		return rep
	}
	if rep := run(); len(rep.On)+len(rep.Coming) != 0 {
		t.Errorf("an empty library has a programme: %+v", rep)
	}

	fillCatalog(t, e, 0, 400)
	run("--dry-run")
	first := run("--weeks", "8")
	if len(first.On) != 6 || len(first.Coming) == 0 {
		t.Fatalf("%d rows on, %d coming", len(first.On), len(first.Coming))
	}
	if from := first.Coming[0].From; from <= time.Now().Format(time.DateOnly) {
		t.Errorf("the first row to come starts on %s", from)
	}

	fillCatalog(t, e, 400, 400)
	again := run("--weeks", "8")
	themes := func(rows []programmeRow) string {
		var out []string
		for _, r := range rows {
			out = append(out, r.Theme)
			for _, t := range r.Titles {
				out = append(out, t.ID)
			}
		}
		return strings.Join(out, " ")
	}
	if themes(first.On) != themes(again.On) {
		t.Errorf("what is on changed:\n%s\n%s", themes(first.On), themes(again.On))
	}
	if !slices.ContainsFunc(again.Coming, func(r programmeRow) bool {
		return slices.ContainsFunc(r.Titles, func(t struct {
			ID string `json:"id"`
		}) bool {
			return t.ID >= "tt7000400"
		})
	}) {
		t.Error("none of the films added since is to come")
	}

	he := runScript(t, e.Root, "programme.sh", "", "--dry-run", "--lang", "he")
	if he.Code != 0 || !strings.Contains(he.Stdout, again.On[0].Name["he"]) || !strings.Contains(he.Stdout, "nothing kept") {
		t.Errorf("in Hebrew: exit %d\n%s%s", he.Code, he.Stdout, he.Stderr)
	}
	if r := runScript(t, e.Root, "ingest.sh", ""); r.Code != 0 || !strings.Contains(r.Stdout, "programme: 6 rows on now") {
		t.Errorf("ingest.sh: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
}

// comingIDs are the titles of the rows to come in programme's JSON.
func comingIDs(t *testing.T, out string) []string {
	t.Helper()
	var rep programmeReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range rep.Coming {
		for _, x := range r.Titles {
			ids = append(ids, x.ID)
		}
	}
	return ids
}
