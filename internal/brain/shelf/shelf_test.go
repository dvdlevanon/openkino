package shelf

import (
	"slices"
	"testing"
)

func TestMake(t *testing.T) {
	mann := Person{ID: "nm0000520", Name: "Michael Mann", Films: []Film{
		director(11524, "1981-03-27", 1100), director(949, "1995-12-15", 7800), director(9008, "1999-11-05", 2600),
		director(1538, "2004-08-05", 6900), director(50001, "1979-03-18", 60),
	}}
	mann.Films[2].IMDb = "tt0140352"
	one := Person{ID: "nm1", Name: "One Film", Films: []Film{director(7, "2000-01-01", 900), director(8, "2001-01-01", 900)}}
	gold := map[int64]bool{949: true, 11524: true, 7: true}
	have := map[int64]bool{11524: true, 949: true, 1538: true, 7: true}
	in := Input{
		Today: today, People: []Person{one, mann},
		Owned: func(f Film) (Owned, bool) {
			if !have[f.TMDB] {
				return Owned{}, false
			}
			return Owned{TitleID: "t" + Key(f), Gold: gold[f.TMDB]}, true
		},
	}
	shelves := Rules{}.Make(in)
	// One Film has one film in the library: no shelf.
	if len(shelves) != 1 {
		t.Fatalf("%d shelves: %+v", len(shelves), shelves)
	}
	s := shelves[0]
	if s.ID != "director-nm0000520" || s.Have != 3 || s.Want != 1 || s.Stars != 2 || s.Gold || len(s.Items) != 4 {
		t.Fatalf("Mann: %+v", s)
	}
	var order []int64
	for _, it := range s.Items {
		order = append(order, it.Film.TMDB)
	}
	if !slices.Equal(order, []int64{11524, 949, 9008, 1538}) || s.Items[2].Key != "tt0140352" || s.Items[2].Owned {
		t.Errorf("items: %v %+v", order, s.Items[2])
	}

	// Unwanted: The Insider leaves the count; the shelf is complete but
	// not gold, until Collateral is gold too.
	in.Unwanted = map[string]bool{"tt0140352": true}
	s = Rules{}.Make(in)[0]
	if s.Want != 0 || s.Stars != 3 || s.Gold || !s.Items[2].Unwanted {
		t.Errorf("unwanted: %+v", s)
	}
	gold[1538] = true
	s = (Rules{}).Make(in)[0]
	if !s.Gold {
		t.Errorf("all gold: %+v", s)
	}
	if w := Wants([]Shelf{s}); len(w) != 0 {
		t.Errorf("wants of a complete shelf: %+v", w)
	}
}

func TestStars(t *testing.T) {
	for _, tt := range []struct{ have, want, stars int }{{1, 9, 1}, {4, 5, 1}, {5, 5, 2}, {9, 1, 2}, {3, 0, 3}} {
		if got := stars(tt.have, tt.want); got != tt.stars {
			t.Errorf("stars(%d, %d) = %d, want %d", tt.have, tt.want, got, tt.stars)
		}
	}
}

func TestWants(t *testing.T) {
	item := func(key string, votes int) Item { return Item{Key: key, Film: Film{Votes: votes}} }
	owned := Item{Key: "o", Owned: true}
	nearly := Shelf{ID: "director-a", Have: 9, Want: 1, Votes: 90000, Items: []Item{owned, item("tt1", 5000)}}
	rare := Shelf{ID: "director-b", Have: 2, Want: 8, Votes: 3000, Items: []Item{owned, item("tt2", 5000), item("tt1", 5000), item("tt3", 600)}}
	got := Wants([]Shelf{rare, nearly})
	var keys []string
	for _, w := range got {
		keys = append(keys, w.Item.Key)
	}
	// tt1 completes a known director: first, once, with both shelves, its
	// best first.
	if !slices.Equal(keys, []string{"tt1", "tt2", "tt3"}) || !slices.Equal(got[0].Shelves, []string{"director-a", "director-b"}) {
		t.Errorf("wants: %v %+v", keys, got[0])
	}
}
