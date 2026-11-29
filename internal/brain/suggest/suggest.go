// Package suggest is the Suggester brain: home-screen rows computed with
// plain rules from a profile's own history and the library. Every row and
// every item in it says why it is there. Watched titles are never
// suggested again, and the seed orders the rows: a new seed, a new order.
//
// Rules is the first implementation, behind the Suggester interface.
package suggest

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Title is a movie or series as the suggester sees it.
type Title struct {
	ID        string
	Kind      string // "movie" or "series"
	Name      string
	Year      int
	Genres    []Genre
	Directors []Person
	Cast      []Person // in billing order
	AddedAt   time.Time
	Episodes  []Episode // series only, any order
}

// Genre is a genre id and its display name.
type Genre struct{ ID, Name string }

// Person is someone in the credits.
type Person struct{ ID, Name string }

// Episode is one episode of a series.
type Episode struct {
	ID             string
	Season, Number int
}

// Watch is one row of the profile's progress: a movie or an episode.
type Watch struct {
	VideoID   string
	Watched   bool
	UpdatedAt time.Time
}

// Filter narrows "Surprise me".
type Filter struct {
	Kind  string // "" for any
	Genre string // genre id, "" for any
}

// Input is everything the rules look at.
type Input struct {
	Library []Title
	History []Watch // the profile's; empty for Guest
	Now     time.Time
	// Seed orders the rows (the profile's, until it shuffles).
	Seed     uint64
	Surprise Filter
	// Limit is the most items per row; 0 means 12.
	Limit int
}

// Row kinds.
const (
	RowNextEpisode   = "next-episode"
	RowDirector      = "director"
	RowActor         = "actor"
	RowGenreDecade   = "genre-decade"
	RowRecentlyAdded = "recently-added"
	RowSurprise      = "surprise"
)

// Item is one suggestion.
type Item struct {
	TitleID string
	VideoID string // the episode to play, for next-episode items
	Reason  string
	// Args are the reason's parts, for an interface to word it in its own
	// language (see Row.Args): "season", "episode"; "days" (recently added).
	Args map[string]string
}

// Row is one row on the home screen. Label and Reason are in English; an
// interface in another language words them from Kind and Args.
type Row struct {
	Kind   string
	Label  string // "More from Michael Mann"
	Reason string // why the row is there
	// Args: "person" and "from" (director, actor), "genre" (an id),
	// "genre_name" and "decade" (genre-decade), "filtered" (surprise).
	Args  map[string]string
	Items []Item
}

// Suggester is the Suggester brain.
type Suggester interface {
	Suggest(in Input) []Row
}

// Rules computes the rows in the spec.
type Rules struct{}

var _ Suggester = Rules{}

// state is the profile's history, by title.
type state struct {
	in       Input
	byID     map[string]*Title
	watched  map[string]bool      // video id → watched
	lastSeen map[string]time.Time // title id → last activity
	done     map[string]bool      // titles not to suggest: watched movies, finished or started series
	recent   []*Title             // titles with activity, most recent first
	rng      *rand.Rand
	limit    int
}

// Suggest implements Suggester. Row order: next episodes, then the
// history rows (rotated), then recently added, then a surprise.
func (Rules) Suggest(in Input) []Row {
	s := newState(in)
	var rows []Row
	if r, ok := s.nextEpisodes(); ok {
		rows = append(rows, r)
	}
	var history []Row
	for _, rule := range []func() (Row, bool){s.director, s.actor, s.genreDecade} {
		if r, ok := rule(); ok {
			history = append(history, r)
		}
	}
	s.rng.Shuffle(len(history), func(i, j int) { history[i], history[j] = history[j], history[i] })
	rows = append(rows, history...)
	if r, ok := s.recentlyAdded(); ok {
		rows = append(rows, r)
	}
	if r, ok := s.surprise(); ok {
		rows = append(rows, r)
	}
	return rows
}

func newState(in Input) *state {
	s := &state{
		in: in, byID: map[string]*Title{}, watched: map[string]bool{},
		lastSeen: map[string]time.Time{}, done: map[string]bool{},
		rng: rand.New(rand.NewPCG(in.Seed, 0x6f70656e6b696e6f)), limit: in.Limit,
	}
	if s.limit <= 0 {
		s.limit = 12
	}
	owner := map[string]string{} // video id → title id
	for i := range in.Library {
		t := &in.Library[i]
		s.byID[t.ID] = t
		owner[t.ID] = t.ID
		for _, e := range t.Episodes {
			owner[e.ID] = t.ID
		}
	}
	for _, w := range in.History {
		tid, ok := owner[w.VideoID]
		if !ok {
			continue // no longer in the library
		}
		if w.Watched {
			s.watched[w.VideoID] = true
		}
		if w.UpdatedAt.After(s.lastSeen[tid]) {
			s.lastSeen[tid] = w.UpdatedAt
		}
	}
	for tid := range s.lastSeen {
		t := s.byID[tid]
		s.recent = append(s.recent, t)
		// A movie is done once watched; a series once started (its next
		// episode has its own row).
		if t.Kind != "series" && s.watched[t.ID] || t.Kind == "series" {
			s.done[t.ID] = true
		}
	}
	slices.SortFunc(s.recent, func(a, b *Title) int {
		return cmp.Or(b.lastSeenAt(s).Compare(a.lastSeenAt(s)), strings.Compare(a.ID, b.ID))
	})
	return s
}

func (t *Title) lastSeenAt(s *state) time.Time { return s.lastSeen[t.ID] }

// candidates are library titles not done, in library order.
func (s *state) candidates(keep func(*Title) bool) []*Title {
	var out []*Title
	for i := range s.in.Library {
		t := &s.in.Library[i]
		if !s.done[t.ID] && keep(t) {
			out = append(out, t)
		}
	}
	return out
}

// take shuffles ts and returns up to the limit as items with reason.
func (s *state) take(ts []*Title, reason string, args map[string]string) []Item {
	s.rng.Shuffle(len(ts), func(i, j int) { ts[i], ts[j] = ts[j], ts[i] })
	var items []Item
	for _, t := range ts[:min(len(ts), s.limit)] {
		items = append(items, Item{TitleID: t.ID, Reason: reason, Args: args})
	}
	return items
}

// nextEpisodes: for each series with activity, the first unwatched episode
// after the last watched one.
func (s *state) nextEpisodes() (Row, bool) {
	var items []Item
	for _, t := range s.recent {
		if t.Kind != "series" {
			continue
		}
		eps := slices.Clone(t.Episodes)
		slices.SortFunc(eps, func(a, b Episode) int {
			return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number))
		})
		last := -1
		for i, e := range eps {
			if s.watched[e.ID] {
				last = i
			}
		}
		for _, e := range eps[last+1:] {
			if !s.watched[e.ID] {
				items = append(items, Item{TitleID: t.ID, VideoID: e.ID, Reason: fmt.Sprintf("Next: S%d E%d", e.Season, e.Number),
					Args: map[string]string{"season": strconv.Itoa(e.Season), "episode": strconv.Itoa(e.Number)}})
				break
			}
		}
		if len(items) == s.limit {
			break
		}
	}
	return Row{Kind: RowNextEpisode, Label: "Next episodes", Reason: "Series you are watching", Items: items}, len(items) > 0
}

// rotate takes an option by the seed, so a new seed takes the next.
func rotate[T any](s *state, options []T) T {
	return options[s.in.Seed%uint64(len(options))]
}

// recentlyWatched are the last n titles the profile watched (a movie to
// the end, or any episode of a series), most recent first.
func (s *state) recentlyWatched(n int) []*Title {
	var out []*Title
	for _, t := range s.recent {
		if len(out) == n {
			break
		}
		if s.watched[t.ID] || slices.ContainsFunc(t.Episodes, func(e Episode) bool { return s.watched[e.ID] }) {
			out = append(out, t)
		}
	}
	return out
}

type personRow struct {
	person Person
	from   *Title
	titles []*Title
}

// people finds, for recently seen titles, the given people (directors or
// leads) who have other unwatched titles in the library.
func (s *state) people(of func(*Title) []Person, has func(*Title, string) bool) []personRow {
	var out []personRow
	seen := map[string]bool{}
	for _, t := range s.recentlyWatched(5) {
		for _, p := range of(t) {
			if seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			titles := s.candidates(func(x *Title) bool { return x.ID != t.ID && has(x, p.ID) })
			if len(titles) > 0 {
				out = append(out, personRow{p, t, titles})
			}
		}
	}
	return out
}

func (s *state) director() (Row, bool) {
	options := s.people(func(t *Title) []Person { return t.Directors },
		func(t *Title, id string) bool {
			return slices.ContainsFunc(t.Directors, func(p Person) bool { return p.ID == id })
		})
	if len(options) == 0 {
		return Row{}, false
	}
	o := rotate(s, options)
	args := map[string]string{"person": o.person.Name, "from": o.from.Name}
	return Row{
		Kind: RowDirector, Label: "More from " + o.person.Name,
		Reason: fmt.Sprintf("You watched %s, directed by %s", o.from.Name, o.person.Name),
		Args:   args,
		Items:  s.take(o.titles, "Directed by "+o.person.Name+", like "+o.from.Name, args),
	}, true
}

// leads are the two top-billed actors.
func leads(t *Title) []Person { return t.Cast[:min(len(t.Cast), 2)] }

func (s *state) actor() (Row, bool) {
	options := s.people(leads,
		func(t *Title, id string) bool {
			return slices.ContainsFunc(leads(t), func(p Person) bool { return p.ID == id })
		})
	if len(options) == 0 {
		return Row{}, false
	}
	o := rotate(s, options)
	args := map[string]string{"person": o.person.Name, "from": o.from.Name}
	return Row{
		Kind: RowActor, Label: "More with " + o.person.Name,
		Reason: fmt.Sprintf("You watched %s, with %s", o.from.Name, o.person.Name),
		Args:   args,
		Items:  s.take(o.titles, "With "+o.person.Name+", like "+o.from.Name, args),
	}, true
}

// genreDecade: the genre and decade the profile has watched most, and what
// in it is still unwatched.
func (s *state) genreDecade() (Row, bool) {
	type key struct {
		genre  Genre
		decade int
	}
	counts := map[key]int{}
	for _, t := range s.recentlyWatched(len(s.recent)) {
		if t.Year == 0 {
			continue
		}
		for _, g := range t.Genres {
			counts[key{g, t.Year / 10 * 10}]++
		}
	}
	var keys []key
	for k := range counts {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b key) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a.decade, b.decade), strings.Compare(a.genre.ID, b.genre.ID))
	})
	for _, k := range keys {
		titles := s.candidates(func(t *Title) bool {
			return t.Year/10*10 == k.decade && slices.ContainsFunc(t.Genres, func(g Genre) bool { return g.ID == k.genre.ID })
		})
		if len(titles) == 0 {
			continue
		}
		label := fmt.Sprintf("Unwatched %s %s", decadeName(k.decade), strings.ToLower(k.genre.Name))
		args := map[string]string{"genre": k.genre.ID, "genre_name": k.genre.Name, "decade": strconv.Itoa(k.decade)}
		return Row{
			Kind: RowGenreDecade, Label: label,
			Reason: fmt.Sprintf("You watch %s %s most", decadeName(k.decade), strings.ToLower(k.genre.Name)),
			Args:   args,
			Items:  s.take(titles, fmt.Sprintf("%s %s, unwatched", decadeName(k.decade), strings.ToLower(k.genre.Name)), args),
		}, true
	}
	return Row{}, false
}

func decadeName(d int) string {
	if d >= 1930 && d < 2000 {
		return fmt.Sprintf("%02ds", d%100)
	}
	return fmt.Sprintf("%ds", d)
}

func (s *state) recentlyAdded() (Row, bool) {
	titles := s.candidates(func(t *Title) bool { return !t.AddedAt.IsZero() })
	slices.SortStableFunc(titles, func(a, b *Title) int { return b.AddedAt.Compare(a.AddedAt) })
	var items []Item
	for _, t := range titles[:min(len(titles), s.limit)] {
		days := int(s.in.Now.Sub(t.AddedAt).Hours() / 24)
		items = append(items, Item{TitleID: t.ID, Reason: "Added " + ago(s.in.Now.Sub(t.AddedAt)),
			Args: map[string]string{"days": strconv.Itoa(max(0, days))}})
	}
	return Row{Kind: RowRecentlyAdded, Label: "Recently added", Reason: "New in the library", Items: items}, len(items) > 0
}

func ago(d time.Duration) string {
	switch days := int(d.Hours() / 24); {
	case d < 24*time.Hour:
		return "today"
	case days == 1:
		return "yesterday"
	case days < 60:
		return fmt.Sprintf("%d days ago", days)
	default:
		return fmt.Sprintf("%d months ago", days/30)
	}
}

func (s *state) surprise() (Row, bool) {
	f := s.in.Surprise
	titles := s.candidates(func(t *Title) bool {
		return (f.Kind == "" || t.Kind == f.Kind) &&
			(f.Genre == "" || slices.ContainsFunc(t.Genres, func(g Genre) bool { return g.ID == f.Genre }))
	})
	if len(titles) == 0 {
		return Row{}, false
	}
	t := titles[s.rng.IntN(len(titles))]
	reason := "Picked at random from what you haven't watched"
	args := map[string]string{}
	if f != (Filter{}) {
		reason = "Picked at random from what you haven't watched, with your filters"
		args["filtered"] = "1"
	}
	return Row{Kind: RowSurprise, Label: "Surprise me", Reason: reason, Args: args, Items: []Item{{TitleID: t.ID, Reason: "Picked at random"}}}, true
}
