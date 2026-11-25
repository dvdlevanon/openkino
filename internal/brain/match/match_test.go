package match

import (
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

func movie(id int64, title string, year int, pop float64) provider.Candidate {
	return provider.Candidate{IDs: meta.IDs{TMDB: id}, Kind: meta.KindMovie, Title: title, OriginalTitle: title, Year: year, Popularity: pop}
}

func TestMatch(t *testing.T) {
	heat95 := movie(949, "Heat", 1995, 45.1)
	heat86 := movie(9399, "Heat", 1986, 8.2)
	thing82 := movie(1091, "The Thing", 1982, 30)
	thing11 := movie(60935, "The Thing", 2011, 20)
	thing51 := movie(10785, "The Thing from Another World", 1951, 5)
	laHaine := provider.Candidate{IDs: meta.IDs{TMDB: 406}, Kind: meta.KindMovie, Title: "Hate", OriginalTitle: "La Haine", Year: 1995}
	bbSeries := provider.Candidate{IDs: meta.IDs{TMDB: 1396}, Kind: meta.KindSeries, Title: "Breaking Bad", Year: 2008, Popularity: 250}
	elCamino := movie(559969, "El Camino: A Breaking Bad Movie", 2019, 40)

	tests := []struct {
		name    string
		q       Query
		cands   []provider.Candidate
		best    int64   // TMDB id of the expected best, 0 for none
		minConf float64 // confidence at least
		maxConf float64 // and at most
		reason  string  // contained in the reason
	}{
		{"title and year", Query{"Heat", 1995, meta.KindMovie}, []provider.Candidate{heat95, heat86}, 949, 0.99, 1, "the title matches, so does the year"},
		{"the less popular one by year", Query{"Heat", 1986, meta.KindMovie}, []provider.Candidate{heat95, heat86}, 9399, 0.99, 1, "Heat (1986)"},
		{"no year: ambiguous", Query{"Heat", 0, meta.KindMovie}, []provider.Candidate{heat95, heat86}, 949, 0, 0.5,
			"Heat (1995) and Heat (1986) fit about equally; there is no year to tell them apart"},
		{"remakes without a year", Query{"The Thing", 0, ""}, []provider.Candidate{thing82, thing11, thing51}, 1091, 0, 0.5, "fit about equally"},
		{"remake with a year", Query{"The Thing", 2011, ""}, []provider.Candidate{thing82, thing11, thing51}, 60935, 0.99, 1, "The Thing (2011)"},
		{"one candidate, no year", Query{"Heat", 0, ""}, []provider.Candidate{heat95}, 949, AutoAccept, 0.8, "no year to check"},
		{"year one off", Query{"Amelie", 2002, meta.KindMovie}, []provider.Candidate{movie(194, "Amélie", 2001, 30)}, 194, AutoAccept, 0.9, "the year is one off (2001, not 2002)"},
		{"accents and articles", Query{"Lord of the Rings Fellowship of the Ring", 2001, ""},
			[]provider.Candidate{movie(120, "The Lord of the Rings: The Fellowship of the Ring", 2001, 90), movie(121, "The Lord of the Rings: The Two Towers", 2002, 80)}, 120, 0.9, 1, "the title"},
		{"original title", Query{"La Haine", 1995, ""}, []provider.Candidate{laHaine}, 406, 0.99, 1, "the title matches"},
		{"sequel is not the film", Query{"The Matrix", 1999, ""},
			[]provider.Candidate{movie(604, "The Matrix Reloaded", 2003, 60), movie(603, "The Matrix", 1999, 80)}, 603, 0.99, 1, "The Matrix (1999)"},
		{"kind decides", Query{"Breaking Bad", 0, meta.KindSeries}, []provider.Candidate{elCamino, bbSeries}, 1396, AutoAccept, 0.8, "Breaking Bad (2008)"},
		{"poor match", Query{"Qwerty Uiop", 2010, ""}, []provider.Candidate{movie(1, "Something Else Entirely", 2010, 3)}, 1, 0, 0.5, "the title is different"},
		{"wrong year only", Query{"Heat", 2020, meta.KindMovie}, []provider.Candidate{heat95, heat86}, 949, 0, 0.6, "fit about equally"},
		{"punctuation and ampersand", Query{"Fast and Furious 6", 2013, ""}, []provider.Candidate{movie(82992, "Fast & Furious 6", 2013, 50)}, 82992, 0.99, 1, "the title matches"},
		{"apostrophes", Query{"Oceans Eleven", 2001, ""}, []provider.Candidate{movie(161, "Ocean's Eleven", 2001, 50)}, 161, 0.99, 1, "the title matches"},
		{"none", Query{"Heat", 1995, ""}, nil, 0, 0, 0, "no candidates"},
		// Only one has the title and the year exactly: clear, though the
		// runner-up is close.
		{"exact beats close", Query{"Beauty and the Beast", 1991, meta.KindMovie},
			[]provider.Candidate{movie(10020, "Beauty and the Beast", 1991, 80), movie(5, "Beauty and the Beasts", 1991, 1)}, 10020, 0.99, 1, "the title matches, so does the year"},
		{"two exact stay ambiguous", Query{"After Hours", 1985, meta.KindMovie},
			[]provider.Candidate{movie(10843, "After Hours", 1985, 20), movie(7, "After Hours", 1985, 1)}, 10843, 0, 0.5, "fit about equally"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Rules{}.Match(tt.q, tt.cands)
			var got int64
			if d.Best != nil {
				got = d.Best.IDs.TMDB
			}
			if got != tt.best {
				t.Errorf("best = %d, want %d (%s)", got, tt.best, d.Reason)
			}
			if d.Confidence < tt.minConf || d.Confidence > tt.maxConf {
				t.Errorf("confidence %.3f, want %.2f-%.2f (%s)", d.Confidence, tt.minConf, tt.maxConf, d.Reason)
			}
			if !strings.Contains(d.Reason, tt.reason) {
				t.Errorf("reason %q lacks %q", d.Reason, tt.reason)
			}
			if len(d.Ranked) != len(tt.cands) {
				t.Errorf("ranked %d of %d", len(d.Ranked), len(tt.cands))
			}
			for i := 1; i < len(d.Ranked); i++ {
				if d.Ranked[i].Score > d.Ranked[i-1].Score {
					t.Errorf("ranking out of order: %+v", d.Ranked)
				}
			}
		})
	}
}

func TestAmbiguousIsBelowAutoAccept(t *testing.T) {
	// The point of the brain: ambiguous cases must not be accepted alone.
	d := Rules{}.Match(Query{Title: "Heat"}, []provider.Candidate{movie(949, "Heat", 1995, 45), movie(9399, "Heat", 1986, 8)})
	if d.Confidence >= AutoAccept {
		t.Errorf("ambiguous match accepted: %.2f %s", d.Confidence, d.Reason)
	}
	// Popularity breaks the tie in the ranking only.
	if d.Ranked[0].Candidate.Year != 1995 {
		t.Errorf("ranked %+v", d.Ranked)
	}
}

func TestSimilarity(t *testing.T) {
	tests := []struct {
		a, b     string
		min, max float64
	}{
		{"Heat", "heat", 1, 1},
		{"Amelie", "Amélie", 1, 1},
		{"The Matrix", "Matrix", 1, 1},
		{"Avengers: Endgame", "Avengers Endgame", 1, 1},
		{"Spider-Man", "Spider Man", 1, 1},
		{"Heat", "Heath", 0.75, 0.85},
		{"The Matrix", "The Matrix Reloaded", 0.6, 0.7},
		{"Heat", "Something Else", 0, 0.3},
		{"היט", "היט", 1, 1},
		{"", "Heat", 0, 0},
	}
	for _, tt := range tests {
		if got := similarity(tt.a, tt.b); got < tt.min || got > tt.max {
			t.Errorf("similarity(%q, %q) = %.3f, want %.2f-%.2f", tt.a, tt.b, got, tt.min, tt.max)
		}
	}
}
