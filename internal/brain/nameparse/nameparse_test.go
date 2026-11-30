package nameparse

import (
	"os"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

// want is the part of a Result a case checks; Confidence is checked as a
// minimum.
type want struct {
	kind, title string
	year        int
	season, ep  int
	epEnd       int
	epTitle     string
	of          int
	imdb        string
	tmdb        int64
	group       string
	minConf     float64
}

func check(t *testing.T, in Input, got Result, w want) {
	t.Helper()
	if got.Kind != w.kind || got.Title != w.title || got.Year != w.year ||
		got.Season != w.season || got.Episode != w.ep || got.EpisodeEnd != w.epEnd ||
		(w.epTitle != "" && got.EpisodeTitle != w.epTitle) || got.Of != w.of ||
		got.IMDb != w.imdb || got.TMDB != w.tmdb || (w.group != "" && got.Group != w.group) {
		t.Errorf("%q:\n got %+v\nwant %+v", in.Path, got, w)
	}
	if got.Confidence < w.minConf {
		t.Errorf("%q: confidence %.2f < %.2f (%s)", in.Path, got.Confidence, w.minConf, got.Reason)
	}
	if got.Reason == "" {
		t.Errorf("%q: no reason", in.Path)
	}
}

func TestMovies(t *testing.T) {
	m := meta.KindMovie
	tests := []struct {
		path string
		want want
	}{
		{"Heat.1995.1080p.BluRay.x264-AMIABLE.mkv", want{kind: m, title: "Heat", year: 1995, group: "AMIABLE", minConf: 0.8}},
		{"Heat (1995)/Heat (1995).mkv", want{kind: m, title: "Heat", year: 1995, minConf: 0.8}},
		{"The.Matrix.1999.REMASTERED.2160p.UHD.BluRay.x265.10bit.HDR.DTS-HD.MA.TrueHD.7.1.Atmos-SWTYBLZ.mkv", want{kind: m, title: "The Matrix", year: 1999, group: "SWTYBLZ", minConf: 0.8}},
		{"2001.A.Space.Odyssey.1968.1080p.BluRay.x264.mkv", want{kind: m, title: "2001 A Space Odyssey", year: 1968, minConf: 0.8}},
		{"1917.2019.1080p.WEBRip.x264-RARBG.mp4", want{kind: m, title: "1917", year: 2019, group: "RARBG", minConf: 0.8}},
		{"Blade.Runner.2049.2017.2160p.mkv", want{kind: m, title: "Blade Runner 2049", year: 2017, minConf: 0.8}},
		{"1917.mkv", want{kind: m, title: "1917", minConf: 0.5}},
		// A year in parentheses before the title wins over the folder's (an upload's).
		{"(1970) Beneath The Planet Of The Apes 1080p (moviesbyrizzo upl) (2022)/(1970) Beneath The Planet Of The Apes 1080p (moviesbyrizzo upl).mp4",
			want{kind: m, title: "Beneath The Planet Of The Apes", year: 1970, minConf: 0.8}},
		{"(500) Days of Summer (2009)/500 Days of Summer (2009)  [1080p x265 10bit FS69 Joy].mp4", want{kind: m, title: "500 Days of Summer", year: 2009, minConf: 0.8}},
		// A year in square brackets before the title too.
		{"[1985] After Hours.avi", want{kind: m, title: "After Hours", year: 1985, minConf: 0.8}},
		{"[YTS.MX] Parasite (2019) [1080p] [BluRay] [5.1]/Parasite.2019.1080p.BluRay.x264.AAC5.1-[YTS.MX].mp4", want{kind: m, title: "Parasite", year: 2019, minConf: 0.8}},
		{"Star.Wars.Episode.IV.A.New.Hope.1977.1080p.mkv", want{kind: m, title: "Star Wars Episode IV A New Hope", year: 1977, minConf: 0.8}},
		{"Mission.Impossible.Dead.Reckoning.Part.One.2023.mkv", want{kind: m, title: "Mission Impossible Dead Reckoning Part One", year: 2023, minConf: 0.8}},
		{"the.lord.of.the.rings.the.fellowship.of.the.ring.2001.extended.edition.mkv", want{kind: m, title: "the lord of the rings the fellowship of the ring", year: 2001, minConf: 0.8}},
		{"Avengers: Endgame (2019).mkv", want{kind: m, title: "Avengers: Endgame", year: 2019, minConf: 0.8}},
		{"WALL-E.2008.720p.mkv", want{kind: m, title: "WALL-E", year: 2008, minConf: 0.8}},
		{"Spider-Man.Into.the.Spider-Verse.2018.mkv", want{kind: m, title: "Spider-Man Into the Spider-Verse", year: 2018, minConf: 0.8}},
		{"היט 1995.mkv", want{kind: m, title: "היט", year: 1995, minConf: 0.8}},
		{"Amélie (2001)/Amelie.2001.1080p.BluRay.mkv", want{kind: m, title: "Amelie", year: 2001, minConf: 0.8}},
		{"Some Movie Without A Year.mkv", want{kind: m, title: "Some Movie Without A Year", minConf: 0.5}},
		{"Heat.1080p.BluRay.mkv", want{kind: m, title: "Heat", minConf: 0.5}},
		{"Charlottes.Web.1973.mkv", want{kind: m, title: "Charlottes Web", year: 1973, minConf: 0.8}},
		{"Charlottes Web.mkv", want{kind: m, title: "Charlottes Web", minConf: 0.5}},
		{"Some.Film.WEB.1080p.mkv", want{kind: m, title: "Some Film", minConf: 0.5}},
		// The folder says more than the file.
		{"Heat (1995)/movie.mkv", want{kind: m, title: "Heat", year: 1995, minConf: 0.8}},
		{"Heat (1995)/heat.mkv", want{kind: m, title: "Heat", year: 1995, minConf: 0.8}},
		// Hard hints.
		{"Heat.tt0113277.mkv", want{kind: m, title: "Heat tt0113277", imdb: "tt0113277", minConf: 1}},
		{"Heat {tmdb-949}/Heat.mkv", want{kind: m, title: "Heat", tmdb: 949, minConf: 1}},
		{"Heat (1995) [imdbid-tt0113277]/Heat.mkv", want{kind: m, title: "Heat", year: 1995, imdb: "tt0113277", minConf: 1}},
		{"Heat (1995) [tmdbid=949]/Heat.mkv", want{kind: m, title: "Heat", year: 1995, tmdb: 949, minConf: 1}},
	}
	for _, tt := range tests {
		in := Input{Path: tt.path, Siblings: 1}
		check(t, in, Rules{}.Parse(in), tt.want)
	}
}

func TestSeries(t *testing.T) {
	s := meta.KindSeries
	tests := []struct {
		path     string
		siblings int
		want     want
	}{
		{"Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv", 7, want{kind: s, title: "Breaking Bad", season: 1, ep: 4, group: "DEMAND", minConf: 0.9}},
		{"Breaking.Bad.S01E04.Cancer.Man.720p.BluRay.mkv", 1, want{kind: s, title: "Breaking Bad", season: 1, ep: 4, epTitle: "Cancer Man", minConf: 0.9}},
		{"breaking.bad.s01e04.mkv", 1, want{kind: s, title: "breaking bad", season: 1, ep: 4, minConf: 0.9}},
		{"Breaking Bad - 1x04 - Cancer Man.mkv", 1, want{kind: s, title: "Breaking Bad", season: 1, ep: 4, epTitle: "Cancer Man", minConf: 0.8}},
		{"Breaking Bad/S01/E04.mkv", 7, want{kind: s, title: "Breaking Bad", season: 1, ep: 4, minConf: 0.8}},
		{"Breaking Bad/s2/E05.mkv", 7, want{kind: s, title: "Breaking Bad", season: 2, ep: 5, minConf: 0.8}},
		{"Breaking Bad/Season 1/04 - Cancer Man.mkv", 7, want{kind: s, title: "Breaking Bad", season: 1, ep: 4, epTitle: "Cancer Man", minConf: 0.6}},
		{"Breaking Bad (2008)/Season 01/Breaking.Bad.S01E04.mkv", 7, want{kind: s, title: "Breaking Bad", year: 2008, season: 1, ep: 4, minConf: 0.9}},
		// Files right under the series folder are season 1.
		{"Planet Earth/Planet.Earth.E03.Caves.mkv", 11, want{kind: s, title: "Planet Earth", season: 1, ep: 3, epTitle: "Caves", minConf: 0.8}},
		{"Planet Earth/03 - Caves.mkv", 11, want{kind: s, title: "Planet Earth", season: 1, ep: 3, minConf: 0.6}},
		{"Planet Earth/Episode 3.mkv", 11, want{kind: s, title: "Planet Earth", season: 1, ep: 3, minConf: 0.8}},
		{"The.Office.US.S02E01E02.720p.mkv", 1, want{kind: s, title: "The Office US", season: 2, ep: 1, epEnd: 2, minConf: 0.9}},
		{"Friends/Friends.S10E17-E18.The.Last.One.mkv", 18, want{kind: s, title: "Friends", season: 10, ep: 17, epEnd: 18, epTitle: "The Last One", minConf: 0.9}},
		{"Doctor.Who.2005.S01E01.Rose.mkv", 1, want{kind: s, title: "Doctor Who", year: 2005, season: 1, ep: 1, epTitle: "Rose", minConf: 0.9}},
		{"Show.Name.S01.E04.mkv", 1, want{kind: s, title: "Show Name", season: 1, ep: 4, minConf: 0.9}},
		{"Show Name Season 2 Episode 5.mkv", 1, want{kind: s, title: "Show Name", season: 2, ep: 5, minConf: 0.9}},
		{"The Wire/The Wire S01E01.mkv", 13, want{kind: s, title: "The Wire", season: 1, ep: 1, minConf: 0.9}},
		{"Sherlock/Specials/Sherlock.S00E01.The.Abominable.Bride.mkv", 1, want{kind: s, title: "Sherlock", season: 0, ep: 1, epTitle: "The Abominable Bride", minConf: 0.9}},
		{"Sherlock/Season 00/01.mkv", 1, want{kind: s, title: "Sherlock", season: 0, ep: 1, minConf: 0.6}},
		{"Breaking Bad {tmdb-1396}/Season 1/S01E04.mkv", 7, want{kind: s, title: "Breaking Bad", season: 1, ep: 4, tmdb: 1396, minConf: 1}},
		{"[SubsPlease] Frieren - S01E05 (1080p) [ABC123].mkv", 1, want{kind: s, title: "Frieren", season: 1, ep: 5, minConf: 0.9}},
		{"שובר שורות/עונה 1/Breaking.Bad.S01E04.mkv", 7, want{kind: s, title: "Breaking Bad", season: 1, ep: 4, minConf: 0.9}},
		// "EP" after the season.
		{"How to Become a Tyrant/Session 01/How.to.Become.a.Tyrant.S01.EP01.1080p.WEBRip.x264.[ExYuSubs].mp4", 6,
			want{kind: s, title: "How to Become a Tyrant", season: 1, ep: 1, minConf: 0.9}},
		// A miniseries' "1of6": the episode, and how many there are; a
		// broadcaster's name before the title is not the title.
		{"History of World War II/Season 01/10. BBC.Auschwitz.The.Nazis.and.the.Final.Solution/BBC.Auschwitz.The.Nazis.and.the.Final.Solution.1of6.XviD.AC3-moviebox2006.avi", 6,
			want{kind: s, title: "Auschwitz The Nazis and the Final Solution", season: 1, ep: 1, of: 6, minConf: 0.85}},
		{"History of World War II/Season 01/05. BBC Battle Of The Atlantic/BBC.The.Battle.of.the.Atlantic.2of3.Keeping.Secrets.XviD.AC3.EaGlE.avi", 3,
			want{kind: s, title: "The Battle of the Atlantic", season: 1, ep: 2, of: 3, epTitle: "Keeping Secrets", minConf: 0.85}},
		{"BBC.Battlefields.3of4.Bomber.XviD.AC3.EaGlE.avi", 1, want{kind: s, title: "Battlefields", season: 1, ep: 3, of: 4, epTitle: "Bomber", minConf: 0.85}},
		{"Planet Earth Part 2 of 11 Mountains.mkv", 1, want{kind: s, title: "Planet Earth", season: 1, ep: 2, of: 11, epTitle: "Mountains", minConf: 0.85}},
		{"The Blue Planet/Season 2/The.Blue.Planet.3 of 8.mkv", 8, want{kind: s, title: "The Blue Planet", season: 2, ep: 3, of: 8, minConf: 0.85}},
		// A release tag right after the marker is no episode title.
		{"I am A Killer/Season 01/I.AM.A.KILLER.S01E01.WEBRip.x264-eSc.mkv", 10, want{kind: s, title: "I AM A KILLER", season: 1, ep: 1, minConf: 0.9}},
		// A tag that is also a word, at the end, is the title's.
		{"Yes, Prime Minister/Season 02/Yes Prime Minister S02E08 The Tangled Web.mp4", 16,
			want{kind: s, title: "Yes Prime Minister", season: 2, ep: 8, epTitle: "The Tangled Web", minConf: 0.9}},
		{"Show.S01E01.WEB.x264-GRP.mkv", 1, want{kind: s, title: "Show", season: 1, ep: 1, minConf: 0.9}},
		{"Yes, Prime Minister/Season 01/Yes Minister S01E01 Open Government.mp4", 22,
			want{kind: s, title: "Yes Minister", season: 1, ep: 1, epTitle: "Open Government", minConf: 0.9}},
	}
	for _, tt := range tests {
		in := Input{Path: tt.path, Siblings: tt.siblings}
		check(t, in, Rules{}.Parse(in), tt.want)
	}
}

// TestSeasonFromFolder: whether the season is the folder's or the name's.
func TestSeasonFromFolder(t *testing.T) {
	for p, want := range map[string]bool{
		"Sisters/Season 00/10.mp4":                                   true,
		"Planet Earth/Specials/E03.mkv":                              true,
		"Sherlock/Specials/Sherlock.S00E01.The.Abominable.Bride.mkv": false,
		"Breaking Bad/Season 01/Breaking.Bad.S01E04.mkv":             false,
		"Planet Earth/Planet.Earth.E03.Caves.mkv":                    false, // no season folder: season 1 by default
	} {
		got := Rules{}.Parse(Input{Path: p, Siblings: 11})
		if got.Episode < 1 || got.SeasonFromFolder != want {
			t.Errorf("%q: season %d from the folder %v, want %v", p, got.Season, got.SeasonFromFolder, want)
		}
	}
}

func TestNotEpisodes(t *testing.T) {
	// Numbers that are not episode markers.
	for _, p := range []string{
		"Movie.1920x1080.2010.mkv",
		"Ocean's.Eleven.2001.DDP5.1.x264.mkv",
		"Heat (1995)/03.mkv", // a bare number, alone in a movie folder
		"Horror in the East/BBC.Horror.In.The.East.Extra1of2.Timewatch.The.Forgotten.Volunteers.XviD.AC3.avi", // an extra
		"Movie 7of5.mkv", // more than there are
		"Movie 1of1.mkv",
	} {
		got := Rules{}.Parse(Input{Path: p, Siblings: 1})
		if got.Kind != meta.KindMovie || got.Episode != 0 {
			t.Errorf("%q: %+v", p, got)
		}
	}
	// A title that starts with a number, beside other files: the year
	// after it says movie.
	for p, title := range map[string]string{
		"28 Later/28 Weeks Later 2007 1080p BluRay HEVC x265 5.1 BONE.mkv": "28 Weeks Later",
		"28 Later/28.Days.Later.2002.1080p.BluRay.x264.mkv":                "28 Days Later",
		"Movies/Season 1/300 (2006).mkv":                                   "300",
	} {
		got := Rules{}.Parse(Input{Path: p, Siblings: 2})
		if got.Kind != meta.KindMovie || got.Episode != 0 || got.Title != title {
			t.Errorf("%q: %+v", p, got)
		}
	}
}

func TestNFO(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(testkit.Testdata(t, "nfo", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	m := meta.KindMovie
	tests := []struct {
		in   Input
		want want
	}{
		{Input{Path: "Heat/heat.mkv", NFO: read("imdb-url.nfo")}, want{kind: m, title: "heat", imdb: "tt0113277", minConf: 1}},
		{Input{Path: "Heat/heat.mkv", NFO: read("kodi-movie.nfo")}, want{kind: m, title: "Heat", year: 1995, imdb: "tt0113277", tmdb: 949, minConf: 1}},
		// The .nfo's title and year win over the name.
		{Input{Path: "abc.mkv", NFO: "<movie><title>Heat</title><year>1995</year></movie>"}, want{kind: m, title: "Heat", year: 1995, minConf: 0.8}},
		{Input{Path: "x/y.mkv", NFO: "https://www.themoviedb.org/movie/949-heat"}, want{kind: m, title: "x", tmdb: 949, minConf: 1}},
		// A media server's .nfo with the file name as its title: cleaned.
		{Input{Path: "37 Days to war (BBC) (2014) (someone upl) (2014)/37 Days to war (BBC) (2014) (someone upl).mp4",
			NFO: "<movie><title>37 Days to war (BBC) (2014) (someone upl)</title><year>2014</year></movie>"}, want{kind: m, title: "37 Days to war", year: 2014, minConf: 0.8}},
		// A title as a person wrote it is kept, words like "Web" too.
		{Input{Path: "cw.mkv", NFO: "<movie><title>Charlotte's Web</title><year>1973</year></movie>"}, want{kind: m, title: "Charlotte's Web", year: 1973, minConf: 0.8}},
		// A media server's .nfo with the folder's name as its title: cleaned too ("- Heb").
		{Input{Path: "Beauty and the Beast - Heb (1991)/היפה והחיה 1991.avi", NFO: "<movie><title>Beauty and the Beast - Heb</title><year>1991</year></movie>"},
			want{kind: m, title: "Beauty and the Beast", year: 1991, minConf: 0.8}},
	}
	for _, tt := range tests {
		check(t, tt.in, Rules{}.Parse(tt.in), tt.want)
	}

	// A media server's .nfo with the start of the file name as its title:
	// the file's own name reads better, its year is kept.
	in := Input{Path: "I am A Killer/Season 01/I.AM.A.KILLER.S01E01.WEBRip.x264-eSc.mkv", Siblings: 10,
		NFO: "<movie><title>I.AM.A.KILLER.S01E01.WEBRip</title><year>2018</year></movie>"}
	check(t, in, Rules{}.Parse(in), want{kind: meta.KindSeries, title: "I AM A KILLER", year: 2018, season: 1, ep: 1, minConf: 0.9})
}

// TestChannel: a broadcaster's name before a title is dropped, not a
// title that is only the name, nor one in the middle.
func TestChannel(t *testing.T) {
	for p, title := range map[string]string{
		"BBC.The.Nazis.A.Warning.from.History.1997.avi": "The Nazis A Warning from History",
		"PBS Frontline 2019.mkv":                        "Frontline",
		"National Geographic Inside the Mafia 2005.mkv": "Inside the Mafia",
		"BBC.2010.mkv":                  "BBC",
		"Dancing.with.the.BBC.2010.mkv": "Dancing with the BBC",
		"BBCX.Show.2010.mkv":            "BBCX Show",
	} {
		if got := (Rules{}).Parse(Input{Path: p}); got.Title != title {
			t.Errorf("%q: title %q, want %q", p, got.Title, title)
		}
	}
}

func TestNothingUsable(t *testing.T) {
	for _, p := range []string{"S01E04.mkv", "[Group] .mkv"} {
		got := Rules{}.Parse(Input{Path: p})
		if got.Kind != "" || got.Confidence != 0 || got.Reason == "" {
			t.Errorf("%q: %+v", p, got)
		}
	}
}

func TestRelease(t *testing.T) {
	got := Rules{}.Parse(Input{Path: "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv"})
	if got.Release != "Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND" {
		t.Errorf("Release = %q", got.Release)
	}
}
