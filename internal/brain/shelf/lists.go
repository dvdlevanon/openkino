package shelf

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/dvdlevanon/openkino/internal/meta"
)

// Outside lists, made from IMDb's ratings. A curated list (an award's
// winners, a collection) has its own id as its kind.
const (
	ListTop        = "top"        // the best movies
	ListSeries     = "series"     // the best series
	ListDecade     = "decade"     // the best movies of a decade
	ListGenre      = "genre"      // the best movies of a genre
	ListMiniseries = "miniseries" // the best miniseries

	TopMovies     = 250
	TopSeries     = 100
	PerDecade     = 25
	PerGenre      = 50
	TopMiniseries = 50
	// LongList is the longest list kept whole on its shelf: a longer one
	// (a collection of a thousand films) keeps its MaxTitles most voted
	// films the library lacks, so it can still be completed.
	LongList = TopMovies

	// WeightVotes is how many votes weigh as much as the average rating,
	// in IMDb's weighted rating: few votes pull a title to the average.
	WeightVotes = 25000
	// The votes a title needs for a list.
	MinTopVotes    = 25000
	MinSeriesVotes = 10000
	MinDecadeVotes = 5000
	// ListRules is the version of the rules lists are made by: lists made
	// by older rules are made again at once, not a month later. 2: a
	// decade's and a genre's lists weigh votes against the mean of every
	// title (1 used a wrong mean, which put little-known titles first).
	ListRules = 2
	// FirstDecade is the oldest decade with a list.
	FirstDecade = 1930
)

// Genres are the genres with a list: IMDb's name, and the genre's id in
// the library (the slug of TMDB's English name) and its English name.
var Genres = []struct{ IMDb, ID, Name string }{
	{"Action", "action", "Action"},
	{"Adventure", "adventure", "Adventure"},
	{"Animation", "animation", "Animation"},
	{"Comedy", "comedy", "Comedy"},
	{"Crime", "crime", "Crime"},
	{"Documentary", "documentary", "Documentary"},
	{"Family", "family", "Family"},
	{"Fantasy", "fantasy", "Fantasy"},
	{"Horror", "horror", "Horror"},
	{"Mystery", "mystery", "Mystery"},
	{"Romance", "romance", "Romance"},
	{"Sci-Fi", "science-fiction", "Science Fiction"},
	{"Thriller", "thriller", "Thriller"},
	{"War", "war", "War"},
	{"Western", "western", "Western"},
}

// curatedNames are the curated lists' names in English.
var curatedNames = map[string]string{
	"oscar-best-picture":  "Oscar: Best Picture",
	"oscar-nominees":      "Oscar: Best Picture nominees",
	"oscar-international": "Oscar: Best International Feature",
	"oscar-animated":      "Oscar: Best Animated Feature",
	"palme-dor":           "Cannes: Palme d'Or",
	"golden-lion":         "Venice: Golden Lion",
	"golden-bear":         "Berlin: Golden Bear",
	"criterion":           "The Criterion Collection",
	"film-registry":       "National Film Registry",
}

// Rated is a title with its rating.
type Rated struct {
	IMDb   string
	Kind   string // meta.KindMovie or meta.KindSeries
	Title  string
	Year   int
	Votes  int
	Rating float64
	Genres []string // IMDb's names (only for making the lists)
	Mini   bool     // a miniseries (only for making the lists)
}

// List is an outside list: its titles, best first (a curated list in its
// own order).
type List struct {
	ID      string // imdb-top-250, imdb-1990s, imdb-genre-horror, palme-dor
	Kind    string // ListTop, ListSeries, ListDecade, ListGenre, ListMiniseries, or a curated list's id
	Decade  int    // ListDecade only
	Genre   string // ListGenre only: the genre's id
	Curated bool   // a list people made, not one made from ratings
	Entries []Rated
}

// Name is the list's name in English (the UI words its own).
func (l List) Name() string {
	switch l.Kind {
	case ListTop:
		return fmt.Sprintf("IMDb Top %d", TopMovies)
	case ListSeries:
		return fmt.Sprintf("IMDb Top %d series", TopSeries)
	case ListMiniseries:
		return fmt.Sprintf("IMDb Top %d miniseries", TopMiniseries)
	case ListDecade:
		return fmt.Sprintf("Best of the %ds", l.Decade)
	case ListGenre:
		for _, g := range Genres {
			if g.ID == l.Genre {
				return "Best of " + g.Name
			}
		}
		return "Best of " + l.Genre
	}
	return cmp.Or(curatedNames[l.Kind], l.Kind)
}

// MakeLists makes the lists from rated titles: the top movies, the top
// series, the best movies of each decade up to thisYear's, the best of
// each genre and the top miniseries, each by IMDb's weighted rating. A
// list with no title is not made.
func MakeLists(rated []Rated, thisYear int) []List {
	best := func(kind string, minVotes, n int, keep func(Rated) bool) []Rated {
		var in []Rated
		sum, all := 0.0, 0
		for _, r := range rated {
			if r.Kind == kind && r.Votes >= minVotes {
				// The mean is of every title of the kind, not only the kept
				// ones (a decade's, a genre's): few votes pull a title to it.
				sum += r.Rating
				all++
				if keep == nil || keep(r) {
					in = append(in, r)
				}
			}
		}
		if len(in) == 0 {
			return nil
		}
		mean := sum / float64(all)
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
	for _, g := range Genres {
		in := best(meta.KindMovie, MinDecadeVotes, PerGenre, func(r Rated) bool { return slices.Contains(r.Genres, g.IMDb) })
		if len(in) > 0 {
			out = append(out, List{ID: "imdb-genre-" + g.ID, Kind: ListGenre, Genre: g.ID, Entries: in})
		}
	}
	if in := best(meta.KindSeries, MinSeriesVotes, TopMiniseries, func(r Rated) bool { return r.Mini }); len(in) > 0 {
		out = append(out, List{ID: "imdb-top-miniseries", Kind: ListMiniseries, Entries: in})
	}
	for i := range out {
		for j := range out[i].Entries {
			out[i].Entries[j].Genres, out[i].Entries[j].Mini = nil, false
		}
	}
	return out
}

// MakeCurated makes a curated list from its IMDb ids, in its order, with
// what the ratings say of each: a title they lack (not known enough) is
// left out. Nil when none is known.
func MakeCurated(id string, imdb []string, rated map[string]Rated) *List {
	l := List{ID: id, Kind: id, Curated: true}
	seen := map[string]bool{}
	for _, x := range imdb {
		r, ok := rated[x]
		if !ok || seen[x] {
			continue
		}
		seen[x] = true
		r.Genres, r.Mini = nil, false
		l.Entries = append(l.Entries, r)
	}
	if len(l.Entries) == 0 {
		return nil
	}
	return &l
}
