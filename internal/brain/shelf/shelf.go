package shelf

import (
	"cmp"
	"math"
	"slices"
	"strconv"

	"github.com/dvdlevanon/openkino/internal/meta"
)

// Kinds of shelves.
const (
	KindDirector = "director"
	KindProducer = "producer"
	KindActor    = "actor"
	KindList     = "list"
)

// jobs are the people's shelves: the job, how many owned films of it
// make a shelf, and whether only lead roles count (actors).
var jobs = []struct {
	kind, role string
	min        int
	lead       bool
}{
	{KindDirector, meta.RoleDirector, MinDirected, false},
	{KindProducer, meta.RoleProducer, MinProduced, false},
	{KindActor, meta.RoleActor, MinLead, true},
}

// Person is someone with a filmography.
type Person struct {
	ID, Name string
	Films    []Film
}

// Owned is a film the library has: its title, and whether it is gold
// (encoded, with subtitles in every configured language).
type Owned struct {
	TitleID string
	Gold    bool
}

// Input is what shelves are made from.
type Input struct {
	Today  string   // YYYY-MM-DD
	People []Person // everyone with a filmography
	// Owned finds a film in the library.
	Owned func(Film) (Owned, bool)
	// Unwanted are the films the house does not want, by Key.
	Unwanted map[string]bool
	// Lists are the outside lists.
	Lists []List
}

// Item is one film on a shelf.
type Item struct {
	Film     Film
	Key      string // its id for "unwanted": the IMDb id, else tmdb-<n>
	Owned    bool
	TitleID  string // the library title, when owned
	Gold     bool
	Unwanted bool
}

// Shelf is a set of films to complete.
type Shelf struct {
	ID       string // director-nm0000520
	Kind     string
	PersonID string // director shelves
	List     List   // list shelves (its entries left out)
	Name     string
	Items    []Item // in release order
	Have     int    // owned
	Want     int    // missing and wanted
	Stars    int    // 1 started, 2 half or more, 3 complete
	Gold     bool   // complete, and every title gold
	Votes    int    // all its films' votes: how known it is
}

// Complete says nothing wanted is missing.
func (s Shelf) Complete() bool { return s.Want == 0 }

// Key is a film's id for "unwanted".
func Key(f Film) string {
	if f.IMDb != "" {
		return f.IMDb
	}
	return "tmdb-" + strconv.FormatInt(f.TMDB, 10)
}

// Rules is the first ShelfMaker: plain rules.
type Rules struct{}

// Make makes the shelves: a director's shelf when the library has
// MinDirected of the films they directed, a producer's for MinProduced
// they produced, an actor's for MinLead they led (only lead roles on it),
// and a list's for one of its titles. The closest to
// complete come first, the complete ones last.
func (Rules) Make(in Input) []Shelf {
	owned := func(f Film) bool {
		_, ok := in.Owned(f)
		return ok
	}
	var out []Shelf
	for _, p := range in.People {
		for _, j := range jobs {
			s := Shelf{ID: j.kind + "-" + p.ID, Kind: j.kind, PersonID: p.ID, Name: p.Name}
			films := p.Films
			if j.lead {
				films = slices.DeleteFunc(slices.Clone(films), func(f Film) bool { return !Lead(f.Billing) })
			}
			for _, f := range Pick(films, j.role, in.Today, owned) {
				s.add(in, f)
			}
			if s.Have >= j.min {
				out = append(out, s.rate())
			}
		}
	}
	for _, l := range in.Lists {
		s := Shelf{ID: KindList + "-" + l.ID, Kind: KindList, List: List{ID: l.ID, Kind: l.Kind, Decade: l.Decade, Genre: l.Genre, Curated: l.Curated}, Name: l.Name()}
		for _, r := range listEntries(l.Entries, owned) {
			f := Film{IMDb: r.IMDb, Kind: r.Kind, Title: r.Title, Year: r.Year, Votes: r.Votes}
			s.add(in, f)
		}
		if s.Have == 0 {
			continue
		}
		out = append(out, s.rate())
	}
	slices.SortStableFunc(out, func(a, b Shelf) int {
		return cmp.Or(
			cmp.Compare(b2i(a.Complete()), b2i(b.Complete())),
			cmp.Compare(a.Want, b.Want),
			cmp.Compare(b.Have, a.Have),
			cmp.Compare(b.Votes, a.Votes),
			cmp.Compare(a.ID, b.ID),
		)
	})
	return out
}

// listEntries are a list's titles on its shelf: all of them, unless the
// list is longer than LongList; then those owned and the MaxTitles most
// voted of the rest, in the list's order.
func listEntries(entries []Rated, owned func(Film) bool) []Rated {
	if len(entries) <= LongList {
		return entries
	}
	var more []Rated
	for _, r := range entries {
		if !owned(Film{IMDb: r.IMDb, Kind: r.Kind}) {
			more = append(more, r)
		}
	}
	slices.SortStableFunc(more, func(a, b Rated) int { return cmp.Compare(b.Votes, a.Votes) })
	keep := map[string]bool{}
	for _, r := range more[:min(MaxTitles, len(more))] {
		keep[r.IMDb] = true
	}
	var out []Rated
	for _, r := range entries {
		if keep[r.IMDb] || owned(Film{IMDb: r.IMDb, Kind: r.Kind}) {
			out = append(out, r)
		}
	}
	return out
}

// add puts a film on the shelf, owned, unwanted or wanted.
func (s *Shelf) add(in Input, f Film) {
	it := Item{Film: f, Key: Key(f)}
	if o, ok := in.Owned(f); ok {
		it.Owned, it.TitleID, it.Gold = true, o.TitleID, o.Gold
		s.Have++
	} else if in.Unwanted[it.Key] {
		it.Unwanted = true
	} else {
		s.Want++
	}
	s.Votes += f.Votes
	s.Items = append(s.Items, it)
}

// rate sets the stars and gold.
func (s Shelf) rate() Shelf {
	s.Stars = stars(s.Have, s.Want)
	s.Gold = s.Stars == 3 && !slices.ContainsFunc(s.Items, func(it Item) bool { return it.Owned && !it.Gold })
	return s
}

func stars(have, want int) int {
	switch {
	case want == 0:
		return 3
	case have*2 >= have+want:
		return 2
	default:
		return 1
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Wanted is a missing film and the shelves it would fill.
type Wanted struct {
	Item     Item
	Shelves  []string // ids, the one it brings closest to complete first
	Priority float64
}

// Wants lists every missing, wanted film of the shelves once, the most
// worth getting first: the share of its best shelf already owned, times
// how known that shelf is and how known the film is (votes, on a log
// scale). The film that completes a known director comes first.
func Wants(shelves []Shelf) []Wanted {
	at := map[string]int{}
	var out []Wanted
	for _, s := range shelves {
		share := float64(s.Have) / float64(s.Have+s.Want)
		for _, it := range s.Items {
			if it.Owned || it.Unwanted {
				continue
			}
			p := share * math.Log10(1+float64(it.Film.Votes)) * math.Log10(1+float64(s.Votes))
			i, ok := at[it.Key]
			if !ok {
				at[it.Key] = len(out)
				out = append(out, Wanted{Item: it, Shelves: []string{s.ID}, Priority: p})
				continue
			}
			w := &out[i]
			if p > w.Priority {
				w.Priority = p
				w.Shelves = append([]string{s.ID}, w.Shelves...)
			} else {
				w.Shelves = append(w.Shelves, s.ID)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Wanted) int {
		return cmp.Or(cmp.Compare(b.Priority, a.Priority), cmp.Compare(a.Item.Key, b.Item.Key))
	})
	return out
}
