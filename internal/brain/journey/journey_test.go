package journey

import (
	"slices"
	"strings"
	"testing"
)

var (
	tarantino = Person{"nm0000233", "Quentin Tarantino"}
	mann      = Person{"nm0000520", "Michael Mann"}
	pacino    = Person{"nm0000199", "Al Pacino"}
	deniro    = Person{"nm0000134", "Robert De Niro"}
	extra     = Person{"nm9", "Someone Billed Third"}
	crime     = Genre{"crime", "Crime"}
	drama     = Genre{"drama", "Drama"}
)

func film(id, name string, year int, genres []Genre, directors []Person, cast ...Person) Title {
	return Title{ID: id, Kind: "movie", Name: name, Year: year, Genres: genres, Directors: directors, Cast: cast}
}

// library: Tarantino directs four (one without a year), Mann two; Pacino
// leads three, De Niro two, and a third-billed actor is in four.
func library() []Title {
	cd := []Genre{crime, drama}
	return []Title{
		film("tt1", "Reservoir Dogs", 1992, cd, []Person{tarantino}, Person{"nm1", "Harvey Keitel"}, Person{"nm2", "Tim Roth"}, extra),
		film("tt2", "Pulp Fiction", 1994, cd, []Person{tarantino}, Person{"nm3", "John Travolta"}, Person{"nm4", "Uma Thurman"}, extra),
		film("tt3", "Jackie Brown", 1997, cd, []Person{tarantino}, Person{"nm5", "Pam Grier"}, deniro, extra),
		film("tt4", "Untitled Tarantino", 0, cd, []Person{tarantino, tarantino}),
		film("tt5", "Heat", 1995, cd, []Person{mann}, pacino, deniro, extra),
		film("tt6", "The Insider", 1999, []Genre{drama}, []Person{mann}, Person{"nm6", "Russell Crowe"}, pacino),
		film("tt7", "Scarface", 1983, cd, nil, pacino),
		{ID: "tt8", Kind: "series", Name: "A Series", Year: 2008, Genres: []Genre{drama}},
	}
}

func find(js []Journey, id string) *Journey {
	for i := range js {
		if js[i].ID == id {
			return &js[i]
		}
	}
	return nil
}

func TestMake(t *testing.T) {
	js := Rules{}.Make(library())
	var got []string
	for _, j := range js {
		got = append(got, j.ID)
	}
	// Directors, then actors, then eras (newest decade first); biggest
	// first within each. Mann (2), De Niro (2 as a lead), the third-billed
	// actor and the 1980s are too thin.
	want := []string{"director-nm0000233", "actor-nm0000199", "era-1990-drama", "era-1990-crime"}
	if !slices.Equal(got, want) {
		t.Fatalf("journeys %v, want %v", got, want)
	}

	qt := find(js, "director-nm0000233")
	// Release order, the title without a year last, a doubled credit once.
	if !slices.Equal(qt.Titles, []string{"tt1", "tt2", "tt3", "tt4"}) {
		t.Errorf("Tarantino: %v", qt.Titles)
	}
	if qt.Label != "Quentin Tarantino" || qt.Reason != "4 titles directed by Quentin Tarantino" || qt.Group != "" ||
		qt.Args["person_id"] != "nm0000233" || qt.Args["count"] != "4" {
		t.Errorf("Tarantino: %+v", qt)
	}
	al := find(js, "actor-nm0000199")
	if !slices.Equal(al.Titles, []string{"tt7", "tt5", "tt6"}) || !strings.Contains(al.Reason, "Al Pacino in the lead") {
		t.Errorf("Pacino: %+v", al)
	}
	// Eras: grouped by decade; drama has 5 in the 1990s (a film without a
	// year is in no decade).
	dr := find(js, "era-1990-drama")
	if dr.Group != "1990" || dr.Label != "1990s drama" || len(dr.Titles) != 5 || dr.Args["genre"] != "drama" || dr.Args["decade"] != "1990" {
		t.Errorf("1990s drama: %+v", dr)
	}
	if find(js, "era-1990-crime").Titles[0] != "tt1" {
		t.Errorf("1990s crime: %+v", find(js, "era-1990-crime"))
	}
}

func TestMakeEmpty(t *testing.T) {
	if js := (Rules{}).Make(nil); len(js) != 0 {
		t.Errorf("an empty library: %+v", js)
	}
	// The same library twice gives the same journeys in the same order.
	a, b := Rules{}.Make(library()), Rules{}.Make(library())
	if len(a) != len(b) {
		t.Fatal("not the same")
	}
	for i := range a {
		if a[i].ID != b[i].ID || !slices.Equal(a[i].Titles, b[i].Titles) {
			t.Errorf("%d: %v and %v", i, a[i], b[i])
		}
	}
}
