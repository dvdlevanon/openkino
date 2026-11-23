package suggest

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	now      = time.Date(2026, 11, 23, 20, 0, 0, 0, time.UTC)
	mann     = Person{"nm0000520", "Michael Mann"}
	scorsese = Person{"nm0000217", "Martin Scorsese"}
	fincher  = Person{"nm0000399", "David Fincher"}
	pacino   = Person{"nm0000199", "Al Pacino"}
	deniro   = Person{"nm0000134", "Robert De Niro"}
	crime    = Genre{"crime", "Crime"}
	drama    = Genre{"drama", "Drama"}
	thriller = Genre{"thriller", "Thriller"}
	romance  = Genre{"romance", "Romance"}
)

func movie(id, name string, year int, genres []Genre, directors, cast []Person, addedDaysAgo int) Title {
	return Title{ID: id, Kind: "movie", Name: name, Year: year, Genres: genres, Directors: directors, Cast: cast,
		AddedAt: now.Add(-time.Duration(addedDaysAgo) * 24 * time.Hour)}
}

func library() []Title {
	bb := Title{ID: "tt0903747", Kind: "series", Name: "Breaking Bad", Year: 2008, Genres: []Genre{drama, crime}, AddedAt: now.Add(-90 * 24 * time.Hour)}
	for s := 1; s <= 2; s++ {
		for e := 7; e >= 1; e-- { // out of order on purpose
			bb.Episodes = append(bb.Episodes, Episode{ID: "tt0903747-s0" + string(rune('0'+s)) + "e0" + string(rune('0'+e)), Season: s, Number: e})
		}
	}
	return []Title{
		movie("tt0113277", "Heat", 1995, []Genre{crime, drama}, []Person{mann}, []Person{pacino, deniro}, 40),
		movie("tt0114369", "Se7en", 1995, []Genre{crime, thriller}, []Person{fincher}, nil, 35),
		movie("tt0369339", "Collateral", 2004, []Genre{crime, thriller}, []Person{mann}, nil, 30),
		movie("tt0140352", "The Insider", 1999, []Genre{drama}, []Person{mann}, []Person{pacino}, 2),
		movie("tt0099685", "Goodfellas", 1990, []Genre{crime, drama}, []Person{scorsese}, []Person{deniro}, 20),
		movie("tt0112641", "Casino", 1995, []Genre{crime, drama}, []Person{scorsese}, []Person{deniro}, 1),
		movie("tt0086250", "Scarface", 1983, []Genre{crime, drama}, nil, []Person{pacino}, 10),
		movie("tt0211915", "Amélie", 2001, []Genre{romance}, nil, nil, 0),
		bb,
	}
}

// history: Heat yesterday, Se7en last week, Breaking Bad up to S1E4 (E3
// skipped), Casino half watched.
func history() []Watch {
	day := 24 * time.Hour
	return []Watch{
		{VideoID: "tt0113277", Watched: true, UpdatedAt: now.Add(-1 * day)},
		{VideoID: "tt0114369", Watched: true, UpdatedAt: now.Add(-7 * day)},
		{VideoID: "tt0903747-s01e01", Watched: true, UpdatedAt: now.Add(-10 * day)},
		{VideoID: "tt0903747-s01e02", Watched: true, UpdatedAt: now.Add(-9 * day)},
		{VideoID: "tt0903747-s01e04", Watched: true, UpdatedAt: now.Add(-3 * day)},
		{VideoID: "tt0112641", Watched: false, UpdatedAt: now.Add(-2 * day)},
		{VideoID: "tt9999999", Watched: true, UpdatedAt: now}, // no longer in the library
	}
}

func row(rows []Row, kind string) (Row, bool) {
	for _, r := range rows {
		if r.Kind == kind {
			return r, true
		}
	}
	return Row{}, false
}

func ids(r Row) []string {
	var out []string
	for _, it := range r.Items {
		out = append(out, it.TitleID)
	}
	slices.Sort(out)
	return out
}

func TestRowsForAHistory(t *testing.T) {
	rows := Rules{}.Suggest(Input{Library: library(), History: history(), Now: now, Seed: 0})

	// Next episode: after the last watched one (E4), not the skipped E3.
	next, ok := row(rows, RowNextEpisode)
	if !ok || rows[0].Kind != RowNextEpisode || len(next.Items) != 1 ||
		next.Items[0].VideoID != "tt0903747-s01e05" || next.Items[0].Reason != "Next: S1 E5" {
		t.Errorf("next episodes: %+v", next)
	}

	dir, ok := row(rows, RowDirector)
	if !ok || dir.Label != "More from Michael Mann" || dir.Reason != "You watched Heat, directed by Michael Mann" ||
		!slices.Equal(ids(dir), []string{"tt0140352", "tt0369339"}) {
		t.Errorf("director: %+v", dir)
	}
	for _, it := range dir.Items {
		if it.Reason != "Directed by Michael Mann, like Heat" {
			t.Errorf("director item reason %q", it.Reason)
		}
	}

	act, ok := row(rows, RowActor)
	if !ok || act.Label != "More with Al Pacino" || !slices.Equal(ids(act), []string{"tt0086250", "tt0140352"}) ||
		act.Items[0].Reason != "With Al Pacino, like Heat" {
		t.Errorf("actor: %+v", act)
	}

	// Watched: Heat (90s crime, drama) and Se7en (90s crime, thriller), and
	// Breaking Bad (00s drama, crime): 90s crime wins.
	gd, ok := row(rows, RowGenreDecade)
	if !ok || gd.Label != "Unwatched 90s crime" || gd.Reason != "You watch 90s crime most" ||
		!slices.Equal(ids(gd), []string{"tt0099685", "tt0112641"}) {
		t.Errorf("genre-decade: %+v", gd)
	}

	ra, ok := row(rows, RowRecentlyAdded)
	if !ok || ra.Items[0].TitleID != "tt0211915" || ra.Items[0].Reason != "Added today" ||
		ra.Items[1].TitleID != "tt0112641" || ra.Items[1].Reason != "Added yesterday" ||
		ra.Items[2].Reason != "Added 2 days ago" {
		t.Errorf("recently added: %+v", ra)
	}

	sur, ok := row(rows, RowSurprise)
	if !ok || len(sur.Items) != 1 || rows[len(rows)-1].Kind != RowSurprise {
		t.Errorf("surprise: %+v", sur)
	}

	// Watched titles and started series are never suggested (outside the next-episode row).
	for _, r := range rows {
		if r.Kind == RowNextEpisode {
			continue
		}
		for _, it := range r.Items {
			if it.TitleID == "tt0113277" || it.TitleID == "tt0114369" || it.TitleID == "tt0903747" {
				t.Errorf("%s suggests watched %s", r.Kind, it.TitleID)
			}
		}
	}
	for _, r := range rows {
		if r.Label == "" || r.Reason == "" || len(r.Items) == 0 {
			t.Errorf("row without label, reason or items: %+v", r)
		}
		for _, it := range r.Items {
			if it.Reason == "" {
				t.Errorf("%s: item %s without a reason", r.Kind, it.TitleID)
			}
		}
	}
}

func TestRotation(t *testing.T) {
	labels := map[string]bool{}
	orders := map[string]bool{}
	for seed := range uint64(20) {
		rows := Rules{}.Suggest(Input{Library: library(), History: history(), Now: now, Seed: seed})
		if a, ok := row(rows, RowActor); ok {
			labels[a.Label] = true
		}
		var kinds []string
		for _, r := range rows {
			kinds = append(kinds, r.Kind)
		}
		orders[strings.Join(kinds, ",")] = true
		// Fixed places: next episodes first, recently added and surprise last.
		if rows[0].Kind != RowNextEpisode || rows[len(rows)-2].Kind != RowRecentlyAdded || rows[len(rows)-1].Kind != RowSurprise {
			t.Errorf("seed %d: %v", seed, kinds)
		}
	}
	// Both leads of Heat get their turn, and the middle rows change order.
	if !labels["More with Al Pacino"] || !labels["More with Robert De Niro"] {
		t.Errorf("actor rows over 20 visits: %v", labels)
	}
	if len(orders) < 2 {
		t.Errorf("rows never rotate: %v", orders)
	}
	// The same seed gives the same rows.
	a := Rules{}.Suggest(Input{Library: library(), History: history(), Now: now, Seed: 7})
	b := Rules{}.Suggest(Input{Library: library(), History: history(), Now: now, Seed: 7})
	if len(a) != len(b) {
		t.Fatal("same seed, different rows")
	}
	for i := range a {
		if a[i].Label != b[i].Label || !slices.Equal(ids(a[i]), ids(b[i])) {
			t.Errorf("same seed, row %d differs", i)
		}
	}
}

func TestGuest(t *testing.T) {
	// No history: only recently added and a surprise.
	rows := Rules{}.Suggest(Input{Library: library(), Now: now})
	var kinds []string
	for _, r := range rows {
		kinds = append(kinds, r.Kind)
	}
	if !slices.Equal(kinds, []string{RowRecentlyAdded, RowSurprise}) {
		t.Errorf("guest rows %v", kinds)
	}
}

func TestSurpriseFilters(t *testing.T) {
	for seed := range uint64(10) {
		rows := Rules{}.Suggest(Input{Library: library(), Now: now, Seed: seed, Surprise: Filter{Genre: "romance"}})
		s, ok := row(rows, RowSurprise)
		if !ok || s.Items[0].TitleID != "tt0211915" || !strings.Contains(s.Reason, "filters") {
			t.Errorf("surprise: %+v", s)
		}
	}
	rows := Rules{}.Suggest(Input{Library: library(), Now: now, Surprise: Filter{Genre: "western"}})
	if _, ok := row(rows, RowSurprise); ok {
		t.Error("surprise with nothing to pick")
	}
	rows = Rules{}.Suggest(Input{Library: library(), Now: now, Surprise: Filter{Kind: "series"}})
	if s, ok := row(rows, RowSurprise); !ok || s.Items[0].TitleID != "tt0903747" {
		t.Errorf("series surprise: %+v", s)
	}
}

func TestLimit(t *testing.T) {
	rows := Rules{}.Suggest(Input{Library: library(), History: history(), Now: now, Limit: 1})
	for _, r := range rows {
		if len(r.Items) > 1 {
			t.Errorf("%s has %d items", r.Kind, len(r.Items))
		}
	}
}

func TestEmptyLibrary(t *testing.T) {
	if rows := (Rules{}).Suggest(Input{Now: now, History: history()}); len(rows) != 0 {
		t.Errorf("rows from nothing: %+v", rows)
	}
}
