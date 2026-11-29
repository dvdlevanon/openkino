// Package journey is the JourneyMaker brain: runs of library titles worth
// watching in order (a director's films, an actor's lead roles, a
// decade's crime films), made with plain rules. Each journey says why it
// is there. Journeys hold every title they cover, watched or not: people
// re-watch.
//
// Rules is the first implementation, behind the Maker interface.
package journey

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Title is a movie or series as the maker sees it.
type Title struct {
	ID        string
	Kind      string // "movie" or "series"
	Name      string
	Year      int
	Genres    []Genre
	Directors []Person
	Cast      []Person // in billing order
}

// Genre is a genre id and its display name.
type Genre struct{ ID, Name string }

// Person is someone in the credits.
type Person struct{ ID, Name string }

// Kinds of journey.
const (
	KindDirector = "director"
	KindActor    = "actor"
	KindEra      = "era"
)

// Kinds lists the kinds in the order a page shows them.
var Kinds = []string{KindDirector, KindActor, KindEra}

// Journey is a run of titles in the order to watch them.
type Journey struct {
	ID   string // "director-nm0000233", "era-1990-crime"
	Kind string
	// Group is the journey's group within its kind ("1990" for an era),
	// "" when the kind has none.
	Group string
	Label string // in English: "Quentin Tarantino", "1990s crime"
	// Reason says why it is there, in English: "6 films directed by
	// Quentin Tarantino".
	Reason string
	// Args are Label's and Reason's parts, for an interface to word them
	// in its own language: "person", "person_id" (directors, actors);
	// "decade", "genre", "genre_name" (eras); "count" (all).
	Args   map[string]string
	Titles []string // title ids, in order
}

// Maker is the JourneyMaker brain.
type Maker interface {
	Make(library []Title) []Journey
}

// Rules makes the journeys in the spec.
type Rules struct{}

var _ Maker = Rules{}

// The fewest titles a journey of each kind needs.
const (
	MinDirector = 3
	MinActor    = 3
	MinEra      = 4
	// leads is how many of the top-billed actors count as a title's leads.
	leads = 2
)

// Make implements Maker. Journeys come by kind (Kinds), then group
// (newest decade first), then biggest first, then by label.
func (Rules) Make(library []Title) []Journey {
	var out []Journey
	out = append(out, people(library, KindDirector, MinDirector, func(t *Title) []Person { return t.Directors })...)
	out = append(out, people(library, KindActor, MinActor, func(t *Title) []Person { return t.Cast[:min(len(t.Cast), leads)] })...)
	out = append(out, eras(library)...)
	slices.SortStableFunc(out, func(a, b Journey) int {
		return cmp.Or(
			cmp.Compare(slices.Index(Kinds, a.Kind), slices.Index(Kinds, b.Kind)),
			-strings.Compare(a.Group, b.Group),
			cmp.Compare(len(b.Titles), len(a.Titles)),
			strings.Compare(a.Label, b.Label),
			strings.Compare(a.ID, b.ID),
		)
	})
	return out
}

// people makes a journey per person of(t) names on at least least titles.
func people(library []Title, kind string, least int, of func(*Title) []Person) []Journey {
	type entry struct {
		person Person
		titles []*Title
	}
	byID := map[string]*entry{}
	for i := range library {
		t := &library[i]
		seen := map[string]bool{}
		for _, p := range of(t) {
			if p.ID == "" || seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			if byID[p.ID] == nil {
				byID[p.ID] = &entry{person: p}
			}
			byID[p.ID].titles = append(byID[p.ID].titles, t)
		}
	}
	var out []Journey
	for _, e := range byID {
		if len(e.titles) < least {
			continue
		}
		n := len(e.titles)
		what := fmt.Sprintf("%d titles directed by %s", n, e.person.Name)
		if kind == KindActor {
			what = fmt.Sprintf("%d titles with %s in the lead", n, e.person.Name)
		}
		out = append(out, Journey{
			ID: kind + "-" + e.person.ID, Kind: kind, Label: e.person.Name, Reason: what,
			Args:   map[string]string{"person": e.person.Name, "person_id": e.person.ID, "count": strconv.Itoa(n)},
			Titles: inOrder(e.titles),
		})
	}
	return out
}

// eras makes a journey per genre and decade with at least MinEra titles,
// grouped by decade.
func eras(library []Title) []Journey {
	type key struct {
		decade int
		genre  Genre
	}
	by := map[key][]*Title{}
	for i := range library {
		t := &library[i]
		if t.Year == 0 {
			continue
		}
		for _, g := range t.Genres {
			k := key{t.Year / 10 * 10, g}
			by[k] = append(by[k], t)
		}
	}
	var out []Journey
	for k, titles := range by {
		if len(titles) < MinEra {
			continue
		}
		decade := strconv.Itoa(k.decade)
		out = append(out, Journey{
			ID: "era-" + decade + "-" + k.genre.ID, Kind: KindEra, Group: decade,
			Label:  fmt.Sprintf("%ss %s", decade, strings.ToLower(k.genre.Name)),
			Reason: fmt.Sprintf("%d %s titles from the %ss", len(titles), strings.ToLower(k.genre.Name), decade),
			Args:   map[string]string{"decade": decade, "genre": k.genre.ID, "genre_name": k.genre.Name, "count": strconv.Itoa(len(titles))},
			Titles: inOrder(titles),
		})
	}
	return out
}

// inOrder is release order: by year (unknown last), then name, then id.
func inOrder(ts []*Title) []string {
	ts = slices.Clone(ts)
	slices.SortStableFunc(ts, func(a, b *Title) int {
		ya, yb := a.Year, b.Year
		if ya == 0 {
			ya = 1 << 30
		}
		if yb == 0 {
			yb = 1 << 30
		}
		return cmp.Or(cmp.Compare(ya, yb), strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID
	}
	return out
}
