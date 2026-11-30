package shelf

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/dvdlevanon/openkino/internal/meta"
)

// Outside lists, made from IMDb's ratings.
const (
	ListTop    = "top"    // the best movies
	ListSeries = "series" // the best series
	ListDecade = "decade" // the best movies of a decade

	TopMovies = 250
	TopSeries = 100
	PerDecade = 25

	// WeightVotes is how many votes weigh as much as the average rating,
	// in IMDb's weighted rating: few votes pull a title to the average.
	WeightVotes = 25000
	// The votes a title needs for a list.
	MinTopVotes    = 25000
	MinSeriesVotes = 10000
	MinDecadeVotes = 5000
	// FirstDecade is the oldest decade with a list.
	FirstDecade = 1930
)

// Rated is a title with its rating.
type Rated struct {
	IMDb   string
	Kind   string // meta.KindMovie or meta.KindSeries
	Title  string
	Year   int
	Votes  int
	Rating float64
}

// List is an outside list: its titles, best first.
type List struct {
	ID      string // imdb-top-250, imdb-top-series, imdb-1990s
	Kind    string // ListTop, ListSeries, ListDecade
	Decade  int    // ListDecade only
	Entries []Rated
}

// Name is the list's name in English (the UI words its own).
func (l List) Name() string {
	switch l.Kind {
	case ListTop:
		return fmt.Sprintf("IMDb Top %d", TopMovies)
	case ListSeries:
		return fmt.Sprintf("IMDb Top %d series", TopSeries)
	default:
		return fmt.Sprintf("Best of the %ds", l.Decade)
	}
}

// MakeLists makes the lists from rated titles: the top movies, the top
// series, and the best movies of each decade up to thisYear's, each by
// IMDb's weighted rating. A decade with no title has no list.
func MakeLists(rated []Rated, thisYear int) []List {
	best := func(kind string, minVotes, n int, keep func(Rated) bool) []Rated {
		var in []Rated
		sum := 0.0
		for _, r := range rated {
			if r.Kind == kind && r.Votes >= minVotes {
				sum += r.Rating
				if keep == nil || keep(r) {
					in = append(in, r)
				}
			}
		}
		if len(in) == 0 {
			return nil
		}
		mean := sum / float64(len(in))
		score := func(r Rated) float64 {
			v, m := float64(r.Votes), float64(WeightVotes)
			return v/(v+m)*r.Rating + m/(v+m)*mean
		}
		slices.SortStableFunc(in, func(a, b Rated) int {
			return cmp.Or(cmp.Compare(score(b), score(a)), cmp.Compare(b.Votes, a.Votes), cmp.Compare(a.IMDb, b.IMDb))
		})
		return in[:min(n, len(in))]
	}
	var out []List
	if top := best(meta.KindMovie, MinTopVotes, TopMovies, nil); len(top) > 0 {
		out = append(out, List{ID: fmt.Sprintf("imdb-top-%d", TopMovies), Kind: ListTop, Entries: top})
	}
	if top := best(meta.KindSeries, MinSeriesVotes, TopSeries, nil); len(top) > 0 {
		out = append(out, List{ID: "imdb-top-series", Kind: ListSeries, Entries: top})
	}
	for d := FirstDecade; d <= thisYear/10*10; d += 10 {
		in := best(meta.KindMovie, MinDecadeVotes, PerDecade, func(r Rated) bool { return r.Year >= d && r.Year < d+10 })
		if len(in) > 0 {
			out = append(out, List{ID: fmt.Sprintf("imdb-%ds", d), Kind: ListDecade, Decade: d, Entries: in})
		}
	}
	return out
}
