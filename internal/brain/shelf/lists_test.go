package shelf

import (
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
