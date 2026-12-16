// Package programme is the Programmer brain: the editor of simple mode. It
// puts on a few rows of library titles, each with a theme, and changes one
// of them a week, so the house sees a small programme that moves slowly.
//
// The programme has Rows places. Each Thursday the row of one place gives
// way to a new one, in turn, so a row is on for Rows weeks. A row stays
// until the next one of its place starts: when nothing more is planned the
// last rows stay.
//
// Rules is the first implementation, behind the Programmer interface: the
// themes are written (themes.go) and plain rules fill them. The same
// library, history and day give the same programme.
package programme

import (
	"cmp"
	"hash/fnv"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	// Rows is how many rows are on at once, and so how many weeks each is.
	Rows = 6
	// RowSize is the most titles in a row.
	RowSize = 10
	// MinRow is the fewest titles a theme needs to be put on.
	MinRow = 6
	// minSeries is MinRow for series: a house has few, and each is long.
	minSeries = 4
	// TitleRest is how many weeks pass before a title that left returns.
	TitleRest = 26
	// ThemeRest is the same for a theme.
	ThemeRest = 40
	// ChangeDay is the day rows change: the weekend is ahead.
	ChangeDay = time.Thursday

	week = 7 * 24 * time.Hour
	// shortFilm is under how many minutes a film is a short.
	shortFilm = 40
	// leads is how many of the top-billed actors a title is "with".
	leads = 3
	// personFilms is how many films a person needs for a theme.
	personFilms = 8
	// unratedScore stands for a title with no rating. A row has at most
	// maxUnrated of them: they may be anything. A library mostly unrated
	// (its ratings were not fetched) has no such limit.
	unratedScore = 6.6
	maxUnrated   = 1
	// maxFamous is how many titles as known as famous a row has: the great
	// ones are spread over the months, beside ones to discover.
	maxFamous = 4
	famous    = 0.85
	// pickBonus puts an editor's pick before what a theme's rule finds.
	pickBonus = 2.0
)

// Title kinds.
const (
	Movie  = "movie"
	Series = "series"
)

// Person is someone in the credits.
type Person struct{ ID, Name string }

// Title is a movie or series as the editor sees it. Only titles that can be
// played are given.
type Title struct {
	ID        string
	Kind      string
	Name      string // in English, to tell the films of one franchise
	Year      int
	Minutes   int      // a movie's length, or a series' usual episode's
	Genres    []string // ids
	Overview  string   // in English
	Directors []Person
	Cast      []Person // in billing order
	Lists     []string // the outside lists it is on
	Rated     bool
	Score     float64 // its rating, votes weighed in (see Weigh); 0 if not rated
	Fame      float64 // how known it is: 0 unknown, about 1 for what everybody saw
}

func (t *Title) leads() []string {
	var out []string
	for _, p := range t.Cast[:min(leads, len(t.Cast))] {
		out = append(out, p.ID)
	}
	return out
}

// Row is a row of the programme.
type Row struct {
	Place int       // 0 to Rows-1
	From  time.Time // the day it starts, at 00:00 UTC
	Theme string
	// Name and Line say what it is and why, by interface language.
	Name   Text
	Line   Text
	Titles []string // ids, in order
}

// Input is everything the editor looks at.
type Input struct {
	Library []Title
	// Seen are the titles the house finished or began: not offered.
	Seen map[string]bool
	// Out are the titles the house does not want offered. One that starts
	// a franchise keeps the rest of it out too.
	Out map[string]bool
	// Likes is how much the house liked titles it watched: 1 liked, -1 not.
	Likes map[string]float64
	// Before are the rows there were and are (From not after Today), any
	// order. They are never changed.
	Before []Row
	Today  time.Time
	Weeks  int // how many weeks ahead to plan
}

// Programmer is the simple mode's editor.
type Programmer interface {
	// Plan returns the rows to come, by start: those that start after
	// Today, and, when there are none before, the first ones, on now.
	Plan(in Input) []Row
}

// Rules is the editor made of rules.
type Rules struct{}

var _ Programmer = Rules{}

// Day is a time's day, at 00:00 UTC, the form of Row.From.
func Day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// changeDay is the last day rows changed on or before a day.
func changeDay(day time.Time) time.Time {
	return day.AddDate(0, 0, -int((day.Weekday()-ChangeDay+7)%7))
}

// weekNo numbers the weeks between changes.
func weekNo(change time.Time) int { return int(change.Unix() / int64(week/time.Second)) }

// On are the rows on at a day, by place: the last started of each place.
func On(rows []Row, day time.Time) []Row {
	last := map[int]Row{}
	for _, r := range rows {
		if l, ok := last[r.Place]; !r.From.After(day) && (!ok || r.From.After(l.From)) {
			last[r.Place] = r
		}
	}
	return slices.SortedFunc(maps.Values(last), func(a, b Row) int { return a.Place - b.Place })
}

// Plan implements Programmer.
func (Rules) Plan(in Input) []Row {
	e := newEditor(in)
	today := Day(in.Today)
	change := changeDay(today)
	if len(in.Before) == 0 {
		// The first programme: every place at once. The place that changes
		// next comes last, so the best themes stay longest.
		for i := range Rows {
			e.put(change, (weekNo(change)+Rows-i)%Rows)
		}
	}
	for w := 1; w <= in.Weeks; w++ {
		day := change.AddDate(0, 0, 7*w)
		e.put(day, weekNo(day)%Rows)
	}
	return e.rows[len(in.Before):]
}

type editor struct {
	in     Input
	taste  taste
	themes []theme
	rows   []Row               // before, then planned
	fit    map[string][]*Title // the titles each theme may show, by theme
	rated  bool                // most of the library has ratings
}

// newEditor sorts the library into the themes. A title nobody in the house
// may start with is left out: one seen, and a film whose franchise has an
// earlier one unseen.
func newEditor(in Input) *editor {
	e := &editor{in: in, taste: tasteOf(in), themes: slices.Concat(themes, peopleThemes(in.Library)), rows: slices.Clone(in.Before), fit: map[string][]*Title{}}
	n := 0
	for _, t := range in.Library {
		if t.Rated {
			n++
		}
	}
	e.rated = 2*n > len(in.Library)
	first := map[string]*Title{}
	var open []*Title
	for i := range in.Library {
		t := &in.Library[i]
		if in.Seen[t.ID] {
			continue
		}
		open = append(open, t)
		if f := first[franchise(t)]; f == nil || t.Year < f.Year {
			first[franchise(t)] = t
		}
	}
	for _, t := range open {
		if first[franchise(t)] != t || in.Out[t.ID] {
			continue
		}
		for _, th := range e.themes {
			if drawn(th.from, t) && (th.fits(t) || isPick(th.id, t)) {
				e.fit[th.id] = append(e.fit[th.id], t)
			}
		}
	}
	return e
}

// put plans the row that starts at a place on a day; none when no theme has
// enough titles (the row before it stays).
func (e *editor) put(day time.Time, place int) {
	on := slices.DeleteFunc(On(e.rows, day), func(r Row) bool { return r.Place == place })
	groups := map[group]int{}
	for _, r := range on {
		if i := slices.IndexFunc(e.themes, func(t theme) bool { return t.id == r.Theme }); i >= 0 {
			groups[e.themes[i].group]++
		}
	}
	resting, rested := e.resting(day)
	var best *Row
	var bestValue float64
	for _, th := range e.themes {
		if rested[th.about()] || groups[th.group] >= limits[th.group] {
			continue
		}
		if th.season != nil && !th.season.has(int(day.Month())*100+day.Day()) {
			continue
		}
		rng := random(th.id, day)
		titles, value := e.fill(th, resting, rng)
		if len(titles) < MinRow && (th.from != series || len(titles) < minSeries) {
			continue
		}
		value = min(value, 7.5)/2 + rng.Float64()*1.5 // variety over the very best
		switch th.group {
		case byStory:
			value += 0.5 // what a person would think of, not a list
		case inParts:
			value += 1 // few and seldom rated: they would never win
		}
		if th.group != inParts {
			value += float64(len(titles)-RowSize) * 0.1
		}
		if th.season != nil {
			value += 10
		}
		if best == nil || value > bestValue {
			best, bestValue = &Row{Place: place, From: day, Theme: th.id, Name: th.name, Line: th.line, Titles: titles}, value
		}
	}
	if best != nil {
		e.rows = append(e.rows, *best)
	}
}

// resting are the titles and the themes on at a day or that left too
// recently to return.
func (e *editor) resting(day time.Time) (titles, themes map[string]bool) {
	titles, themes = map[string]bool{}, map[string]bool{}
	for _, r := range e.rows {
		left := day // still on
		for _, next := range e.rows {
			if next.Place == r.Place && next.From.After(r.From) && next.From.Before(left) {
				left = next.From
			}
		}
		gone := day.Sub(left)
		if gone < ThemeRest*week {
			themes[theme{id: r.Theme}.about()] = true
		}
		if gone < TitleRest*week {
			for _, id := range r.Titles {
				titles[id] = true
			}
		}
	}
	return titles, themes
}

// fill picks a theme's titles, the best first chosen, and says how good
// they are on average. A row has few famous films, and (unless it is a
// person's) at most one by a director and one with a star.
func (e *editor) fill(th theme, resting map[string]bool, rng *rand.Rand) ([]string, float64) {
	type pick struct {
		t     *Title
		value float64
	}
	var in []pick
	for _, t := range e.fit[th.id] {
		if resting[t.ID] {
			continue
		}
		v := unratedScore
		if t.Rated {
			v = t.Score
		}
		v += e.taste.of(t) + rng.Float64()*1.2
		if isPick(th.id, t) {
			v += pickBonus
		}
		in = append(in, pick{t, v})
	}
	slices.SortStableFunc(in, func(a, b pick) int { return cmp.Compare(b.value, a.value) })
	var out []string
	var sum float64
	used := map[string]bool{}
	var nFamous, nUnrated int
	for _, p := range in {
		if len(out) == RowSize {
			break
		}
		isFamous := p.t.Fame >= famous && !th.famous
		if isFamous && nFamous == maxFamous || e.rated && !p.t.Rated && nUnrated == maxUnrated && p.t.Kind == Movie && th.from == films {
			continue
		}
		var who []string
		if th.group != byPerson && th.from != series && th.from != shorts {
			for _, d := range p.t.Directors {
				who = append(who, d.ID)
			}
			if len(p.t.Cast) > 0 {
				who = append(who, p.t.Cast[0].ID)
			}
		}
		if slices.ContainsFunc(who, func(id string) bool { return used[id] }) {
			continue
		}
		for _, id := range who {
			used[id] = true
		}
		if isFamous {
			nFamous++
		}
		if !p.t.Rated {
			nUnrated++
		}
		out = append(out, p.t.ID)
		sum += p.value
	}
	if len(out) == 0 {
		return nil, 0
	}
	return out, sum / float64(len(out))
}

// drawn reports whether a title is on the shelf a theme draws from.
func drawn(s shelf, t *Title) bool {
	if t.Kind == Series {
		return s == series
	}
	short := t.Minutes > 0 && t.Minutes < shortFilm
	doc := slices.Contains(t.Genres, "documentary")
	kids := slices.Contains(t.Genres, "family") || slices.Contains(t.Genres, "animation")
	switch s {
	case shorts:
		return short && !doc
	case docs:
		return doc && !short
	case family:
		return kids && !doc && !short
	case films:
		return !kids && !doc && !short
	}
	return false
}

var (
	partNumber = regexp.MustCompile(`(?i)[\s,]+(?:(?:part|chapter|episode|vol\.?|volume)\s+)?(?:\d{1,2}|[ivx]+|one|two|three)$`)
	article    = regexp.MustCompile(`^(?:the|a|an) `)
)

// franchise is what the films of one franchise share: the name before its
// number or its subtitle ("Mission: Impossible III", "Rambo: First Blood").
func franchise(t *Title) string {
	n := strings.ToLower(t.Name)
	for _, sep := range []string{" and the ", " – ", " - "} {
		if i := strings.Index(n, sep); i > 0 && strings.Count(n[:i], " ") > 0 {
			n = n[:i]
		}
	}
	if i := strings.Index(n, ":"); i > 2 {
		n = n[:i]
	}
	n = partNumber.ReplaceAllString(n, "")
	return article.ReplaceAllString(strings.TrimSpace(n), "")
}

// peopleThemes are the themes of the directors and actors with enough films.
func peopleThemes(library []Title) []theme {
	directs, acts := map[Person]int{}, map[Person]int{}
	for i := range library {
		t := &library[i]
		if !drawn(films, t) {
			continue
		}
		for _, d := range t.Directors {
			directs[d]++
		}
		for _, a := range t.Cast[:min(leads, len(t.Cast))] {
			acts[a]++
		}
	}
	var out []theme
	for p, n := range directs {
		if n >= personFilms {
			out = append(out, personTheme(p, true))
		}
	}
	for p, n := range acts {
		if n >= personFilms {
			out = append(out, personTheme(p, false))
		}
	}
	slices.SortFunc(out, func(a, b theme) int { return cmp.Compare(a.id, b.id) })
	return out
}

// taste is how much the house likes genres and people, from what it
// watched: a nudge, not a rule.
type taste map[string]float64

func tasteOf(in Input) taste {
	out := taste{}
	for i := range in.Library {
		t := &in.Library[i]
		if l := in.Likes[t.ID]; l != 0 {
			for _, k := range tasteKeys(t) {
				out[k] += l
			}
		}
	}
	return out
}

func tasteKeys(t *Title) []string {
	out := slices.Concat(t.Genres, t.leads())
	for _, d := range t.Directors {
		out = append(out, d.ID)
	}
	return out
}

// of is a title's nudge, within half a point either way.
func (s taste) of(t *Title) float64 {
	var sum float64
	for _, k := range tasteKeys(t) {
		sum += s[k]
	}
	return max(-0.5, min(0.5, sum*0.05))
}

// random is a theme's own dice for a day, so a plan made again from the
// same library comes out the same.
func random(id string, day time.Time) *rand.Rand {
	h := fnv.New64a()
	h.Write([]byte(id))
	return rand.New(rand.NewPCG(uint64(day.Unix()), h.Sum64()))
}

// Weigh is a rating with its votes weighed in: few votes pull it to the
// average film's, weight votes count as much as that average.
func Weigh(rating float64, votes, weight int) float64 {
	const average = 6.3
	v, w := float64(votes), float64(weight)
	return (v*rating + w*average) / (v + w)
}
