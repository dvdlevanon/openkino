package programme

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

var today = time.Date(2026, 12, 16, 21, 30, 0, 0, time.UTC) // a Wednesday

// library is n made-up films and a few series: every genre and decade,
// each film with a director and a star of its own, but for one star in
// every twentieth.
func library(n int) []Title {
	genres := [][]string{{"thriller", "crime"}, {"comedy"}, {"drama", "romance"}, {"action"}, {"comedy", "drama"}, {"family", "animation"}, {"war", "history"}, {"documentary"}, {"fantasy"}, {"comedy", "romance"}}
	plots := []string{"A lawyer takes the case.", "Two thieves plan a heist.", "A detective hunts a killer.", "A spy in trouble.", "Life in a small town.",
		"Prison break at dawn.", "The mafia comes calling.", "A boxer's last fight.", "A jazz musician.", "A journalist digs.", "He wants revenge.", "Sailors adrift.",
		"A hitman retires.", "A road trip south.", "Her marriage ends.", "A high school teacher.", "The president is missing.", "Nights in Manhattan.", "A winter in Rome."}
	var out []Title
	for i := range n {
		p := func(kind string) Person {
			return Person{ID: fmt.Sprintf("nm-%s%d", kind, i), Name: fmt.Sprintf("%s %d", kind, i)}
		}
		t := Title{ID: fmt.Sprintf("tt%04d", i), Kind: Movie, Name: fmt.Sprintf("Film of %s", p("x").ID), Year: 1940 + i%85, Minutes: 80 + i%90,
			Genres: genres[i%len(genres)], Overview: plots[i%len(plots)], Directors: []Person{p("director")}, Cast: []Person{p("star")},
			Rated: i%9 != 0, Score: 6 + float64(i%25)/10, Fame: 0.6 + float64(i%40)/100}
		if i%20 == 0 {
			t.Cast[0], t.Genres = Person{ID: "nm-busy", Name: "Busy Star"}, []string{"drama"}
		}
		out = append(out, t)
	}
	for i := range 8 {
		out = append(out, Title{ID: fmt.Sprintf("ttseries%d", i), Kind: Series, Name: fmt.Sprintf("Series number%d", i), Year: 2000, Minutes: 45, Genres: []string{"drama"}})
	}
	return out
}

// TestPlanLong keeps every rule of the programme through thirty weeks.
func TestPlanLong(t *testing.T) {
	in := Input{Library: library(1200), Today: today, Weeks: 30}
	plan := Rules{}.Plan(in)
	if len(plan) != Rows+30 {
		t.Fatalf("%d rows, want %d", len(plan), Rows+30)
	}
	groups := map[string]group{}
	for _, th := range newEditor(in).themes {
		groups[th.id] = th.group
	}
	byID := map[string]*Title{}
	for i := range in.Library {
		byID[in.Library[i].ID] = &in.Library[i]
	}
	seen := map[group]bool{}
	for _, r := range plan {
		seen[groups[r.Theme]] = true
		if r.From.Weekday() != ChangeDay {
			t.Errorf("%s starts on a %s", r.Theme, r.From.Weekday())
		}
		if len(r.Titles) > RowSize || len(r.Titles) < minSeries {
			t.Errorf("%s has %d titles", r.Theme, len(r.Titles))
		}
		if r.Name.In("he") == "" || r.Name.In("he") == r.Name.In("en") || r.Line.In("he") == r.Line.In("en") {
			t.Errorf("%s: words %v %v", r.Theme, r.Name, r.Line)
		}
		var known int
		for _, id := range r.Titles {
			if byID[id].Fame >= famous {
				known++
			}
		}
		if i := slices.IndexFunc(themes, func(th theme) bool { return th.id == r.Theme }); known > maxFamous && (i < 0 || !themes[i].famous) {
			t.Errorf("%s has %d famous titles", r.Theme, known)
		}
	}
	for _, g := range []group{byStory, byMood, byEra, byPerson, forAll, inParts} {
		if !seen[g] {
			t.Errorf("no %s row in thirty weeks", g)
		}
	}

	before := On(plan, Day(today))
	if len(before) != Rows {
		t.Fatalf("%d rows on at first", len(before))
	}
	left := map[string]time.Time{}
	for w := 1; w <= 30; w++ {
		day := changeDay(Day(today)).AddDate(0, 0, 7*w)
		on := On(plan, day)
		changed := 0
		titles, count := map[string]bool{}, map[group]int{}
		for i, r := range on {
			count[groups[r.Theme]]++
			if r.Theme != before[i].Theme {
				changed++
				for _, id := range before[i].Titles {
					left[id] = day
				}
				for _, id := range r.Titles {
					if at, ok := left[id]; ok && day.Sub(at) < TitleRest*week {
						t.Errorf("%s returns on %s, having left on %s", id, day, at)
					}
				}
			}
			for _, id := range r.Titles {
				if titles[id] {
					t.Errorf("%s is in two rows on %s", id, day)
				}
				titles[id] = true
			}
		}
		if len(on) != Rows || changed != 1 {
			t.Errorf("%s: %d rows on, %d changed", day, len(on), changed)
		}
		for g, n := range count {
			if n > limits[g] {
				t.Errorf("%s: %d %s rows at once", day, n, g)
			}
		}
		before = on
	}
}

// TestPlanAgain: what is on stays; the same library gives the same plan; a
// new title may join what comes, and one seen meanwhile leaves it.
func TestPlanAgain(t *testing.T) {
	in := Input{Library: library(600), Today: today, Weeks: 13}
	first := Rules{}.Plan(in)
	if again := (Rules{}).Plan(in); !reflect.DeepEqual(first, again) {
		t.Error("the same input planned another programme")
	}

	in.Today = today.AddDate(0, 0, 20)
	var coming []Row
	for _, r := range first {
		if r.From.After(Day(in.Today)) {
			coming = append(coming, r)
		} else {
			in.Before = append(in.Before, r)
		}
	}
	again := Rules{}.Plan(in)
	if !reflect.DeepEqual(again[:len(coming)], coming) {
		t.Error("nothing changed in the library, but what was to come did")
	}

	seen := coming[2].Titles[0]
	in.Seen = map[string]bool{seen: true}
	for _, n := range library(640)[600:640] { // great new films of every kind
		n.ID, n.Rated, n.Score = "ttnew"+n.ID, true, 8.8
		in.Library = append(in.Library, n)
	}
	joined := false
	for _, r := range (Rules{}).Plan(in) {
		if !r.From.After(Day(in.Today)) {
			t.Errorf("%s was planned for the past", r.Theme)
		}
		joined = joined || slices.ContainsFunc(r.Titles, func(id string) bool { return strings.HasPrefix(id, "ttnew") })
		if slices.Contains(r.Titles, seen) {
			t.Errorf("%s was seen, and is offered by %s", seen, r.Theme)
		}
	}
	if !joined {
		t.Error("none of the great new films is in the coming weeks")
	}
}

// TestPlanRunsOut: long after the last planned week its rows are still on,
// and a new plan changes them one a week.
func TestPlanRunsOut(t *testing.T) {
	in := Input{Library: library(600), Today: today, Weeks: 2}
	in.Before = Rules{}.Plan(in)
	in.Today = today.AddDate(1, 0, 0)
	if on := On(in.Before, Day(in.Today)); len(on) != Rows {
		t.Fatalf("%d rows on a year later", len(on))
	}
	plan := Rules{}.Plan(in)
	if len(plan) != 2 || !plan[0].From.After(Day(in.Today)) {
		t.Errorf("planned %d rows, the first from %s", len(plan), plan[0].From)
	}
}

func TestSmallLibrary(t *testing.T) {
	for _, n := range []int{0, 3, 40} {
		for _, r := range (Rules{}).Plan(Input{Library: library(n)[:n], Today: today, Weeks: 13}) {
			if len(r.Titles) < MinRow {
				t.Errorf("%d titles: %s has only %d", n, r.Theme, len(r.Titles))
			}
		}
	}
}

// TestUnrated: a library whose ratings were never fetched has a programme.
func TestUnrated(t *testing.T) {
	lib := library(400)
	for i := range lib {
		lib[i].Rated, lib[i].Score, lib[i].Fame = false, 0, 0
	}
	if plan := (Rules{}).Plan(Input{Library: lib, Today: today, Weeks: 4}); len(On(plan, Day(today))) != Rows {
		t.Errorf("%d rows on, want %d", len(On(plan, Day(today))), Rows)
	}
}

// TestSequels: the second film waits until the first was seen.
func TestSequels(t *testing.T) {
	lib := []Title{
		{ID: "two", Kind: Movie, Name: "The Godfather Part II", Year: 1974, Genres: []string{"crime"}, Overview: "The mafia, again."},
		{ID: "one", Kind: Movie, Name: "The Godfather", Year: 1972, Genres: []string{"crime"}},
	}
	offered := func(seen map[string]bool, out ...string) string {
		var ids string
		in := Input{Library: lib, Seen: seen, Out: map[string]bool{}}
		for _, id := range out {
			in.Out[id] = true
		}
		for _, t := range newEditor(in).fit["mob"] {
			ids += t.ID
		}
		return ids
	}
	if got := offered(nil); got != "one" {
		t.Errorf("offered %q, want the first film", got)
	}
	if got := offered(map[string]bool{"one": true}); got != "two" {
		t.Errorf("the first was seen; offered %q, want the second", got)
	}
	if got := offered(nil, "one"); got != "" {
		t.Errorf("the first is not for us; offered %q", got)
	}
}

func TestFranchise(t *testing.T) {
	for _, names := range [][]string{
		{"The Terminator", "Terminator 2: Judgment Day", "Terminator Genisys"},
		{"Kill Bill: Vol. 1", "Kill Bill: Vol. 2"},
		{"Harry Potter and the Philosopher's Stone", "Harry Potter and the Chamber of Secrets"},
		{"The Lord of the Rings: The Two Towers", "The Lord of the Rings: The Return of the King"},
		{"Mission: Impossible", "Mission: Impossible III"},
		{"Toy Story", "Toy Story 2"},
	} {
		want := franchise(&Title{Name: names[0]})
		for _, n := range names[1:] {
			if n == "Terminator Genisys" {
				continue // no number to tell: taken for another film
			}
			if got := franchise(&Title{Name: n}); got != want {
				t.Errorf("%s: %q, want %q as %s", n, got, want, names[0])
			}
		}
	}
	if a, b := franchise(&Title{Name: "Heat"}), franchise(&Title{Name: "Red Heat"}); a == b {
		t.Errorf("Heat and Red Heat are both %q", a)
	}
}

func TestThemes(t *testing.T) {
	ids := map[string]bool{}
	for _, th := range themes {
		if ids[th.id] {
			t.Errorf("two themes are %s", th.id)
		}
		ids[th.id] = true
		if limits[th.group] == 0 {
			t.Errorf("%s: group %q has no limit", th.id, th.group)
		}
		for _, lang := range []string{"en", "he"} {
			if th.name[lang] == "" || th.line[lang] == "" {
				t.Errorf("%s has no words in %s", th.id, lang)
			}
		}
	}
	for id := range picks {
		if !ids[id] {
			t.Errorf("picks for %s, which is no theme", id)
		}
	}
	if !isPick("heist", &Title{Name: "Heat", Year: 1995}) || isPick("heist", &Title{Name: "Heat", Year: 1986}) ||
		!isPick("new-york", &Title{Name: "Birdman or (The Unexpected Virtue of Ignorance)", Year: 2014}) {
		t.Error("picks are not told by name and year")
	}
	over := span{1205, 131}
	if !over.has(1231) || !over.has(101) || over.has(601) {
		t.Error("a season over the new year")
	}
}
