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
		{"title and year", Query{Title: "Heat", Year: 1995, Kind: meta.KindMovie}, []provider.Candidate{heat95, heat86}, 949, 0.99, 1, "the title matches, so does the year"},
		{"the less popular one by year", Query{Title: "Heat", Year: 1986, Kind: meta.KindMovie}, []provider.Candidate{heat95, heat86}, 9399, 0.99, 1, "Heat (1986)"},
		{"no year: ambiguous", Query{Title: "Heat", Year: 0, Kind: meta.KindMovie}, []provider.Candidate{heat95, heat86}, 949, 0, 0.5,
			"Heat (1995) and Heat (1986) fit about equally; there is no year to tell them apart"},
		{"remakes without a year", Query{Title: "The Thing", Year: 0, Kind: ""}, []provider.Candidate{thing82, thing11, thing51}, 1091, 0, 0.5, "fit about equally"},
		{"remake with a year", Query{Title: "The Thing", Year: 2011, Kind: ""}, []provider.Candidate{thing82, thing11, thing51}, 60935, 0.99, 1, "The Thing (2011)"},
		{"one candidate, no year", Query{Title: "Heat", Year: 0, Kind: ""}, []provider.Candidate{heat95}, 949, AutoAccept, 0.8, "no year to check"},
		{"year one off", Query{Title: "Amelie", Year: 2002, Kind: meta.KindMovie}, []provider.Candidate{movie(194, "Amélie", 2001, 30)}, 194, AutoAccept, 0.9, "the year is one off (2001, not 2002)"},
		{"accents and articles", Query{Title: "Lord of the Rings Fellowship of the Ring", Year: 2001, Kind: ""},
			[]provider.Candidate{movie(120, "The Lord of the Rings: The Fellowship of the Ring", 2001, 90), movie(121, "The Lord of the Rings: The Two Towers", 2002, 80)}, 120, 0.9, 1, "the title"},
		{"original title", Query{Title: "La Haine", Year: 1995, Kind: ""}, []provider.Candidate{laHaine}, 406, 0.99, 1, "the title matches"},
		{"sequel is not the film", Query{Title: "The Matrix", Year: 1999, Kind: ""},
			[]provider.Candidate{movie(604, "The Matrix Reloaded", 2003, 60), movie(603, "The Matrix", 1999, 80)}, 603, 0.99, 1, "The Matrix (1999)"},
		{"kind decides", Query{Title: "Breaking Bad", Year: 0, Kind: meta.KindSeries}, []provider.Candidate{elCamino, bbSeries}, 1396, AutoAccept, 0.8, "Breaking Bad (2008)"},
		{"poor match", Query{Title: "Qwerty Uiop", Year: 2010, Kind: ""}, []provider.Candidate{movie(1, "Something Else Entirely", 2010, 3)}, 1, 0, 0.5, "the title is different"},
		{"wrong year only", Query{Title: "Heat", Year: 2020, Kind: meta.KindMovie}, []provider.Candidate{heat95, heat86}, 949, 0, 0.6, "fit about equally"},
		{"punctuation and ampersand", Query{Title: "Fast and Furious 6", Year: 2013, Kind: ""}, []provider.Candidate{movie(82992, "Fast & Furious 6", 2013, 50)}, 82992, 0.99, 1, "the title matches"},
		{"apostrophes", Query{Title: "Oceans Eleven", Year: 2001, Kind: ""}, []provider.Candidate{movie(161, "Ocean's Eleven", 2001, 50)}, 161, 0.99, 1, "the title matches"},
		{"Hebrew spelt fuller", Query{Title: "צ'ארלי וחצי", Year: 1974, Kind: meta.KindMovie},
			[]provider.Candidate{{IDs: meta.IDs{TMDB: 13521}, Kind: meta.KindMovie, Title: "Charlie And A Half", OriginalTitle: "צ'רלי וחצי", Year: 1974},
				movie(27331, "Charley Varrick", 1973, 10)}, 13521, AutoAccept, 1, "the title is close"},
		{"none", Query{Title: "Heat", Year: 1995, Kind: ""}, nil, 0, 0, 0, "no candidates"},
		// Only one has the title and the year exactly: clear, though the
		// runner-up is close.
		{"exact beats close", Query{Title: "Beauty and the Beast", Year: 1991, Kind: meta.KindMovie},
			[]provider.Candidate{movie(10020, "Beauty and the Beast", 1991, 80), movie(5, "Beauty and the Beasts", 1991, 1)}, 10020, 0.99, 1, "the title matches, so does the year"},
		{"two exact stay ambiguous", Query{Title: "After Hours", Year: 1985, Kind: meta.KindMovie},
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
		{"צ'רלי וחצי", "צ׳רלי וחצי", 1, 1},        // apostrophe or geresh
		{"צ'ארלי וחצי", "צ'רלי וחצי", 0.85, 0.95}, // spelt fuller
		{"", "Heat", 0, 0},
	}
	for _, tt := range tests {
		if got := similarity(tt.a, tt.b); got < tt.min || got > tt.max {
			t.Errorf("similarity(%q, %q) = %.3f, want %.2f-%.2f", tt.a, tt.b, got, tt.min, tt.max)
		}
	}
}

func series(id int64, title string, year int, pop float64) provider.Candidate {
	return provider.Candidate{IDs: meta.IDs{TMDB: id}, Kind: meta.KindSeries, Title: title, OriginalTitle: title, Year: year, Popularity: pop}
}

// TestConfirm: an unclear series is settled by what the name says about
// its episode, when only one candidate fits it.
func TestConfirm(t *testing.T) {
	yes80 := series(4549, "Yes Minister", 1980, 20)
	yes04 := series(48907, "Yes, Minister", 2004, 1)
	atl02 := series(76385, "Battle of the Atlantic", 2002, 2)
	atl20 := series(286774, "Battle of the Atlantic", 2020, 3)
	bf14 := series(100319, "Battlefields", 2014, 4)
	bf01 := series(92460, "Battlefields", 2001, 1)
	ep := func(titles ...string) Facts { return Facts{Known: true, HasEpisode: true, EpisodeTitles: titles} }
	count := func(n int) Facts { return Facts{Known: true, HasEpisode: true, SeasonEpisodes: n} }
	tests := []struct {
		name  string
		q     Query
		cands []provider.Candidate
		ids   map[int64]Facts // by TMDB id
		best  int64           // 0: left as it was (ambiguous)
		why   string
	}{
		{"the episode title", Query{Title: "Yes Minister", Kind: meta.KindSeries, Season: 1, Episode: 1, EpisodeTitle: "Open Government"},
			[]provider.Candidate{yes80, yes04}, map[int64]Facts{4549: ep("Open Government"), 48907: ep("Episode 1")},
			4549, `its S01E01 is "Open Government", as the name says`},
		{"a spelling apart", Query{Title: "Battlefields", Kind: meta.KindSeries, Season: 1, Episode: 1, EpisodeTitle: "ElAlamein", Of: 4},
			[]provider.Candidate{bf14, bf01}, map[int64]Facts{100319: ep("Gettysburg"), 92460: ep("El Alamein")}, 92460, "El"},
		{"the count", Query{Title: "The Battle of the Atlantic", Kind: meta.KindSeries, Season: 1, Episode: 2, Of: 3},
			[]provider.Candidate{atl20, atl02}, map[int64]Facts{76385: count(3), 286774: count(5)},
			76385, `its season 1 has 3 episodes, as the name's "2 of 3" says`},
		// The episode title over the count: both seasons have three.
		{"the title over the count", Query{Title: "The Battle of the Atlantic", Kind: meta.KindSeries, Season: 1, Episode: 2, EpisodeTitle: "Keeping Secrets", Of: 3},
			[]provider.Candidate{atl20, atl02}, map[int64]Facts{76385: {Known: true, HasEpisode: true, SeasonEpisodes: 3, EpisodeTitles: []string{"Keeping Secrets"}},
				286774: {Known: true, HasEpisode: true, SeasonEpisodes: 3, EpisodeTitles: []string{"1941-1942"}}}, 76385, `its S01E02 is "Keeping Secrets"`},
		{"a short title", Query{Title: "Yes Prime Minister", Kind: meta.KindSeries, Season: 1, Episode: 4, EpisodeTitle: "The Key"},
			[]provider.Candidate{series(12597, "Yes, Prime Minister", 1986, 5), series(92256, "Yes, Prime Minister", 2013, 2)},
			map[int64]Facts{12597: ep("The Key"), 92256: ep("A Diplomatic Dilemma")}, 12597, `"The Key"`},
		{"both fit", Query{Title: "Battle of the Atlantic", Kind: meta.KindSeries, Season: 1, Episode: 2, Of: 3},
			[]provider.Candidate{atl20, atl02}, map[int64]Facts{76385: count(3), 286774: count(3)}, 0, ""},
		{"no such episode", Query{Title: "Yes Minister", Kind: meta.KindSeries, Season: 3, Episode: 9, EpisodeTitle: "Open Government"},
			[]provider.Candidate{yes80, yes04}, map[int64]Facts{4549: {Known: true}, 48907: {Known: true}}, 0, ""},
		{"not known", Query{Title: "Yes Minister", Kind: meta.KindSeries, Season: 1, Episode: 1, EpisodeTitle: "Open Government"},
			[]provider.Candidate{yes80, yes04}, map[int64]Facts{4549: {EpisodeTitles: []string{"Open Government"}}}, 0, ""},
		{"too common an episode title", Query{Title: "Yes Minister", Kind: meta.KindSeries, Season: 1, Episode: 1, EpisodeTitle: "Pilot"},
			[]provider.Candidate{yes80, yes04}, map[int64]Facts{4549: ep("Pilot"), 48907: ep("Something")}, 0, ""},
		// The count alone is common: it needs a close title.
		{"the count, another title", Query{Title: "Battle of the Atlantic", Kind: meta.KindSeries, Season: 1, Episode: 1, Of: 3},
			[]provider.Candidate{series(1, "Battle of the Atlantic: The Ocean Story", 2010, 1), series(2, "Battle of the Atlantic: Convoys at War", 2012, 1)},
			map[int64]Facts{1: count(3), 2: count(6)}, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Rules{}.Match(tt.q, tt.cands)
			if d.Confidence >= AutoAccept {
				t.Fatalf("clear before Confirm: %s", d.Reason)
			}
			facts := map[int]Facts{}
			for i, r := range d.Ranked {
				if f, ok := tt.ids[r.Candidate.IDs.TMDB]; ok {
					facts[i] = f
				}
			}
			got := Rules{}.Confirm(tt.q, d, facts)
			if tt.best == 0 {
				if got.Confidence != d.Confidence || got.Reason != d.Reason {
					t.Errorf("changed: %.2f %s", got.Confidence, got.Reason)
				}
				return
			}
			if got.Best == nil || got.Best.IDs.TMDB != tt.best || got.Confidence < AutoAccept || !strings.Contains(got.Reason, tt.why) {
				t.Errorf("got %+v %.2f %s", got.Best, got.Confidence, got.Reason)
			}
			if len(got.Ranked) != len(d.Ranked) {
				t.Errorf("ranked %d of %d", len(got.Ranked), len(d.Ranked))
			}
		})
	}
}

func TestConfirmCandidates(t *testing.T) {
	d := Rules{}.Match(Query{Title: "Mars", Kind: meta.KindSeries},
		[]provider.Candidate{series(68427, "Mars", 2016, 30), series(1, "Mars", 2004, 1), movie(2, "Mars", 2010, 9),
			series(3, "Veronica Mars", 2004, 50), series(4, "Something Else", 2000, 1)})
	q := Query{Title: "Mars", Kind: meta.KindSeries, Season: 1, Episode: 1, EpisodeTitle: "Novo Mundo"}
	var ids []int64
	for _, i := range ConfirmCandidates(q, d, 2) {
		ids = append(ids, d.Ranked[i].Candidate.IDs.TMDB)
	}
	if len(ids) != 2 || ids[0] == 2 || ids[1] == 2 || ids[0] == 4 {
		t.Errorf("looked at %v", ids)
	}
	for _, q := range []Query{
		{Title: "Mars", Season: 1, Episode: 1},                        // nothing to compare
		{Title: "Mars", Season: 1, Episode: 1, EpisodeTitle: "Pilot"}, // too common
		{Title: "Mars", Season: 1, Episode: 1, EpisodeTitle: "The"},   // cut off
		{Title: "Mars", Season: 1, EpisodeTitle: "Novo Mundo"},        // no episode
	} {
		if got := ConfirmCandidates(q, d, 5); got != nil {
			t.Errorf("%+v: %v", q, got)
		}
	}
}
