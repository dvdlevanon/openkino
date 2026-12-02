package shelf

import (
	"fmt"
	"slices"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
)

func movie(id string, year, votes int, rating float64) Rated {
	return Rated{IMDb: id, Kind: meta.KindMovie, Title: id, Year: year, Votes: votes, Rating: rating}
}

func ids(rs []Rated) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.IMDb)
	}
	return out
}

func TestMakeLists(t *testing.T) {
	rated := []Rated{
		movie("heat", 1995, 700000, 8.3),
		movie("shawshank", 1994, 3000000, 9.3),
		movie("cult", 1996, 26000, 9.7), // rated higher, but few votes: pulled to the mean, under Shawshank
		movie("thief", 1981, 30000, 7.3),
		movie("rare", 1975, 6000, 8.0), // too few for the top, enough for its decade
		{IMDb: "bb", Kind: meta.KindSeries, Title: "Breaking Bad", Year: 2008, Votes: 2100000, Rating: 9.5},
	}
	lists := MakeLists(rated, 2026)
	var names []string
	for _, l := range lists {
		names = append(names, l.ID)
	}
	if !slices.Equal(names, []string{"imdb-top-250", "imdb-top-series", "imdb-1970s", "imdb-1980s", "imdb-1990s"}) {
		t.Fatalf("lists: %v", names)
	}
	if got := ids(lists[0].Entries); !slices.Equal(got, []string{"shawshank", "cult", "heat", "thief"}) {
		t.Errorf("top: %v", got)
	}
	if lists[0].Name() != "IMDb Top 250" || lists[1].Name() != "IMDb Top 100 series" || lists[4].Name() != "Best of the 1990s" || lists[4].Decade != 1990 {
		t.Errorf("names: %q %q %q", lists[0].Name(), lists[1].Name(), lists[4].Name())
	}
	if got := ids(lists[2].Entries); !slices.Equal(got, []string{"rare"}) {
		t.Errorf("1970s: %v", got)
	}
}

func TestMakeListShelves(t *testing.T) {
	lists := MakeLists([]Rated{movie("heat", 1995, 700000, 8.3), movie("shawshank", 1994, 3000000, 9.3), movie("thief", 1981, 30000, 7.3)}, 2026)
	owned := map[string]bool{"heat": true, "thief": true}
	shelves := Rules{}.Make(Input{Today: today, Lists: lists, Owned: func(f Film) (Owned, bool) {
		return Owned{TitleID: f.IMDb}, owned[f.IMDb]
	}})
	by := map[string]Shelf{}
	for _, s := range shelves {
		by[s.ID] = s
	}
	// The 1990s and the top have Heat; the 1980s are complete with Thief.
	if len(shelves) != 3 || by["list-imdb-1980s"].Stars != 3 || by["list-imdb-top-250"].Have != 2 || by["list-imdb-top-250"].Want != 1 {
		t.Fatalf("list shelves: %+v", by)
	}
	if top := by["list-imdb-top-250"]; top.Kind != KindList || top.List.Kind != ListTop || top.Items[0].Key != "shawshank" || top.Items[0].Owned {
		t.Errorf("top: %+v", top)
	}
}

func TestMakeGenreAndMiniseriesLists(t *testing.T) {
	horror := func(id string, votes int, rating float64) Rated {
		r := movie(id, 1980, votes, rating)
		r.Genres = []string{"Horror", "Mystery"}
		return r
	}
	rated := []Rated{
		horror("shining", 1100000, 8.4),
		horror("alien", 950000, 8.5),
		{IMDb: "drama", Kind: meta.KindMovie, Year: 1980, Votes: 50000, Rating: 9.9, Genres: []string{"Drama"}}, // a genre with no list
		{IMDb: "chernobyl", Kind: meta.KindSeries, Year: 2019, Votes: 950000, Rating: 9.3, Mini: true},
		{IMDb: "bb", Kind: meta.KindSeries, Year: 2008, Votes: 2100000, Rating: 9.5},
	}
	by := map[string]List{}
	for _, l := range MakeLists(rated, 2026) {
		by[l.ID] = l
	}
	h, ok := by["imdb-genre-horror"]
	if !ok || h.Kind != ListGenre || h.Genre != "horror" || h.Name() != "Best of Horror" || !slices.Equal(ids(h.Entries), []string{"alien", "shining"}) {
		t.Errorf("horror: %+v", h)
	}
	if h.Entries[0].Genres != nil {
		t.Error("a list keeps its titles' genres")
	}
	if _, ok := by["imdb-genre-mystery"]; !ok {
		t.Error("a title with two genres is on both lists")
	}
	if _, ok := by["imdb-genre-drama"]; ok {
		t.Error("drama has no list")
	}
	if m := by["imdb-top-miniseries"]; m.Kind != ListMiniseries || !slices.Equal(ids(m.Entries), []string{"chernobyl"}) || m.Name() != "IMDb Top 50 miniseries" {
		t.Errorf("miniseries: %+v", m)
	}
	if s := by["imdb-top-series"]; !slices.Equal(ids(s.Entries), []string{"bb", "chernobyl"}) {
		t.Errorf("series: %v", ids(s.Entries))
	}
}

func TestMakeCurated(t *testing.T) {
	rated := map[string]Rated{"godfather": movie("godfather", 1972, 2000000, 9.2), "heat": movie("heat", 1995, 700000, 8.3)}
	l := MakeCurated("oscar-best-picture", []string{"heat", "obscure", "godfather", "heat"}, rated)
	if l == nil || !l.Curated || l.Kind != "oscar-best-picture" || l.Name() != "Oscar: Best Picture" || !slices.Equal(ids(l.Entries), []string{"heat", "godfather"}) {
		t.Errorf("curated: %+v", l)
	}
	if MakeCurated("palme-dor", []string{"obscure"}, rated) != nil {
		t.Error("a list of titles the ratings do not know")
	}
	if (List{Kind: "new-list"}).Name() != "new-list" {
		t.Error("an unknown curated list is named by its id")
	}
}

// A list longer than LongList keeps its owned titles and the MaxTitles
// most voted others, in the list's order.
func TestLongListShelf(t *testing.T) {
	var entries []Rated
	for i := range 1000 {
		entries = append(entries, movie(fmt.Sprintf("tt%04d", i), 1990, 10000+i, 7))
	}
	long := List{ID: "criterion", Kind: "criterion", Curated: true, Entries: entries}
	short := List{ID: "oscar-best-picture", Kind: "oscar-best-picture", Curated: true, Entries: entries[:LongList]}
	shelves := Rules{}.Make(Input{Today: today, Lists: []List{long, short}, Owned: func(f Film) (Owned, bool) {
		return Owned{TitleID: f.IMDb}, f.IMDb == "tt0003"
	}})
	by := map[string]Shelf{}
	for _, s := range shelves {
		by[s.ID] = s
	}
	c := by["list-criterion"]
	if c.Have != 1 || c.Want != MaxTitles || c.Items[0].Key != "tt0003" || c.Items[1].Key != fmt.Sprintf("tt%04d", 1000-MaxTitles) || c.Items[MaxTitles].Key != "tt0999" {
		t.Errorf("criterion: have %d want %d, first %s %s", c.Have, c.Want, c.Items[0].Key, c.Items[1].Key)
	}
	if s := by["list-oscar-best-picture"]; s.Have+s.Want != LongList {
		t.Errorf("a list of %d is cut: %d", LongList, s.Have+s.Want)
	}
}

// A decade's or genre's list weighs votes against the mean of every
// title: a film with few votes does not outrank a known one by them.
func TestNarrowListWeighsVotes(t *testing.T) {
	var rated []Rated
	for i := range 100 { // the rest of the world: other decades
		rated = append(rated, movie(fmt.Sprintf("other%d", i), 2010, 50000, 6.5))
	}
	rated = append(rated, movie("classic", 1975, 1500000, 8.6), movie("obscure", 1975, 5100, 8.0))
	for _, l := range MakeLists(rated, 2026) {
		if l.ID == "imdb-1970s" && !slices.Equal(ids(l.Entries), []string{"classic", "obscure"}) {
			t.Errorf("1970s: %v", ids(l.Entries))
		}
	}
}

// Each list keeps only its length: a decade's best PerDecade.
func TestListsKeepTheirLength(t *testing.T) {
	var rated []Rated
	for i := range 3 * PerDecade {
		rated = append(rated, movie(fmt.Sprintf("m%d", i), 1975, 30000+i, 7))
	}
	for _, l := range MakeLists(rated, 2026) {
		if l.ID == "imdb-1970s" && len(l.Entries) != PerDecade {
			t.Errorf("1970s: %d titles", len(l.Entries))
		}
	}
}
