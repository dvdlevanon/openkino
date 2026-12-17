// Package shelf is the ShelfMaker brain: shelves are sets of titles the
// house can complete (a director's films, an outside list), made by plain
// rules from what the library has and what the filmographies and lists
// say it could have.
package shelf

import (
	"cmp"
	"slices"
)

// Rules for what a shelf holds.
const (
	// MinVotes is how known a film must be to count: an unknown short or
	// a TV appearance never keeps a shelf from completing.
	MinVotes = 500
	// MaxTitles caps a shelf (plus every title owned), so it can still be
	// completed.
	MaxTitles = 40
	// MinDirected is how many library films make a director a shelf;
	// MinProduced a producer (producers have many more films).
	MinDirected = 2
	MinProduced = 3
	// MinLead is how many library films an actor must lead to have a
	// shelf: billed in the top LeadBilling.
	MinLead     = 3
	LeadBilling = 3
)

// Lead says whether an actor's billing (1 the first, 0 unknown) is a lead
// role.
func Lead(billing int) bool { return billing >= 1 && billing <= LeadBilling }

// Film is one film a person made.
type Film struct {
	TMDB        int64
	IMDb        string
	Kind        string // "" for a movie of a filmography
	Title       string
	Year        int    // when there is no release date (lists)
	Released    string // YYYY-MM-DD; "" when not released
	Jobs        []string
	Billing     int
	Votes       int
	Documentary bool
}

// Counts says whether a film the library lacks belongs on a shelf: it is
// out (released by today, YYYY-MM-DD) and known enough.
func Counts(f Film, today string) bool {
	return f.Released != "" && f.Released <= today && f.Votes >= MinVotes
}

// Pick is the films of a person's shelf for one job: those that count and
// those owned, at most MaxTitles not owned (the most voted), in release
// order.
func Pick(films []Film, job, today string, owned func(Film) bool) []Film {
	var mine, more []Film
	for _, f := range films {
		switch {
		case !slices.Contains(f.Jobs, job):
		case owned(f):
			mine = append(mine, f)
		case Counts(f, today):
			more = append(more, f)
		}
	}
	if room := max(MaxTitles-len(mine), 0); len(more) > room {
		slices.SortStableFunc(more, func(a, b Film) int { return cmp.Compare(b.Votes, a.Votes) })
		more = more[:room]
	}
	out := append(mine, more...)
	slices.SortStableFunc(out, func(a, b Film) int {
		return cmp.Or(cmp.Compare(released(a), released(b)), cmp.Compare(a.Title, b.Title))
	})
	return out
}

// released orders unknown dates last.
func released(f Film) string {
	if f.Released == "" {
		return "9999"
	}
	return f.Released
}
