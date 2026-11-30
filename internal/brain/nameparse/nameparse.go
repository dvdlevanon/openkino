// Package nameparse is the NameParser brain: it reads what a raw file's
// path says about the video in it (title, year, season and episode, the
// release name) and any hard hints (an IMDb id in the name, {tmdb-…}, an
// .nfo file). It returns its decision with a confidence and a reason.
//
// Rules is the first implementation. Callers use the Parser interface, so
// another one can replace it.
package nameparse

import (
	"fmt"
	"html"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/dvdlevanon/openkino/internal/meta"
)

// Input is one video file found in raw/.
type Input struct {
	// Path is the file's path relative to raw/, slash-separated, e.g.
	// "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.mkv".
	Path string
	// NFO is the text of an .nfo file that came with it, if any.
	NFO string
	// Siblings is how many video files share the file's folder (itself
	// included). Several files in one folder make bare numbers ("03 -
	// Caves.mkv") read as episodes.
	Siblings int
}

// Result is what the path says.
type Result struct {
	Kind  string // meta.KindMovie or meta.KindSeries ("" if nothing usable)
	Title string // the movie's or the series' title
	Year  int    // 0 if unknown; a series' first year
	// Episodes only.
	Season       int
	Episode      int
	EpisodeEnd   int // last episode of a multi-episode file (S01E01E02), else 0
	EpisodeTitle string
	// Of is how many episodes the name says the series has ("1of6",
	// "Part 2 of 3"), else 0.
	Of int
	// SeasonFromFolder: the season is the season folder's ("Season 00/
	// 10.mp4"), not the file name's ("S00E10").
	SeasonFromFolder bool
	// Hard hints: when set, they decide the match.
	IMDb string
	TMDB int64
	// Release is the file's name without its extension, kept for
	// subtitle matching.
	Release string
	Group   string // release group, e.g. "AMIABLE"

	Confidence float64 // 0 to 1
	Reason     string
}

// Parser is the NameParser brain.
type Parser interface {
	Parse(in Input) Result
}

// Rules parses names with fixed rules for the usual release and folder
// conventions.
type Rules struct{}

var _ Parser = Rules{}

var (
	reIMDb     = regexp.MustCompile(`\btt\d{7,10}\b`)
	reTMDBTag  = regexp.MustCompile(`(?i)[\[{(]\s*tmdb(?:id)?\s*[-=: ]\s*(\d+)\s*[\]})]`)
	reIMDbTag  = regexp.MustCompile(`(?i)[\[{(]\s*imdb(?:id)?\s*[-=: ]\s*(tt\d{7,10})\s*[\]})]`)
	reNFOTMDB  = regexp.MustCompile(`(?i)<uniqueid[^>]*type="tmdb"[^>]*>\s*(\d+)\s*<|<tmdbid>\s*(\d+)\s*<|themoviedb\.org/(movie|tv)/(\d+)`)
	reNFOTitle = regexp.MustCompile(`(?is)<title>\s*(.*?)\s*</title>`)
	reNFOYear  = regexp.MustCompile(`(?is)<year>\s*(\d{4})\s*</year>`)
	reNFOShow  = regexp.MustCompile(`(?i)<tvshow>|<episodedetails>|themoviedb\.org/tv/`)

	// Episode markers, most explicit first.
	reSxE      = regexp.MustCompile(`(?i)(?:^|[ ._\-\[(])s(\d{1,2})[ ._-]?ep?(\d{1,3})(?:[ ._-]?-?[ ._-]?ep?(\d{1,3}))?(?:$|[ ._\-\])])`)
	reNxN      = regexp.MustCompile(`(?i)(?:^|[ ._\-\[(])(\d{1,2})x(\d{2,3})(?:$|[ ._\-\])])`)
	reSeasonEp = regexp.MustCompile(`(?i)(?:^|[ ._-])season[ ._-]?(\d{1,2})[ ._-]*episode[ ._-]?(\d{1,3})(?:$|[ ._-])`)
	// "1of6", "1 of 6", "Part.2.of.3": a miniseries' episode and how
	// many there are (not "Extra1of2", an extra).
	reOfN     = regexp.MustCompile(`(?i)(?:^|[ ._\-\[(])(?:part[ ._-]?)?(\d{1,2})[ ._-]?of[ ._-]?(\d{1,2})(?:$|[ ._\-\])])`)
	reEpOnly  = regexp.MustCompile(`(?i)(?:^|[ ._\-\[(])(?:e|ep|episode)[ ._-]?(\d{1,3})(?:$|[ ._\-\])])`)
	reLeadNum = regexp.MustCompile(`^(\d{1,3})(?:$|[ ._-])`)
	// "Season 1" in the languages people name folders in.
	reSeasonDir = regexp.MustCompile(`(?i)^(?:season|series|staffel|saison|temporada|stagione|seizoen|sezon|сезон|עונה|s)[ ._-]?(\d{1,2})$`)
	reSpecials  = regexp.MustCompile(`(?i)^specials?$`)

	reYear = regexp.MustCompile(`(?:19|20)\d{2}`)
	// A year as a word: a bare number followed by one ("28 Weeks Later
	// 2007 1080p") starts a movie's title, not an episode.
	reWordYear = regexp.MustCompile(`(?:^|[ ._\-(\[])(?:19|20)\d{2}(?:$|[ ._\-)\]])`)
	reLeadYear = regexp.MustCompile(`^[(\[]((?:19|20)\d{2})[)\]][ ._-]*`)
	reEndYear  = regexp.MustCompile(`\s*\((?:19|20)\d{2}\)\s*$`)
	reBrackets = regexp.MustCompile(`\[[^\]]*\]|\{[^}]*\}`)
	reParens   = regexp.MustCompile(`\([^)]*\)`)
	reGroup    = regexp.MustCompile(`-([A-Za-z0-9]+)$`)
	reSpaces   = regexp.MustCompile(`\s+`)
)

// tags are words that end a title in a release name.
var tags = func() map[string]bool {
	m := map[string]bool{}
	for _, t := range strings.Fields(`
		2160p 1080p 1080i 720p 576p 480p 4k uhd hdr hdr10 dv dolby vision 10bit 8bit sdr
		bluray blu-ray bdrip brrip bdremux remux web web-dl webdl webrip hdtv hdrip dvdrip dvd dvdscr
		cam ts hdcam amzn nf dsnp hmax atvp hulu
		x264 x265 h264 h.264 h265 h.265 hevc avc xvid divx av1 vp9
		aac aac2 aac5 ac3 eac3 dd dd5 ddp ddp5 dts dts-hd truehd atmos flac mp3 opus 5.1 7.1 2.0
		proper repack rerip extended unrated uncut directors dc imax remastered theatrical limited internal
		multi dual dubbed subbed hebsub hebrew heb eng english complete`) {
		m[t] = true
	}
	return m
}()

// Parse implements Parser.
func (Rules) Parse(in Input) Result {
	p := path.Clean(strings.ReplaceAll(in.Path, `\`, "/"))
	dirs := strings.Split(p, "/")
	file := dirs[len(dirs)-1]
	dirs = dirs[:len(dirs)-1]
	base := strings.TrimSuffix(file, path.Ext(file))

	r := Result{Release: base}
	if m := reGroup.FindStringSubmatch(stripBrackets(base)); m != nil && strings.ContainsAny(base, ". ") && hasTag(base) {
		r.Group = m[1]
	}
	hints(&r, p, in.NFO)

	// The folder structure: [series folder] [season folder] file.
	seasonDir, seriesDir := -1, ""
	if n := len(dirs); n > 0 {
		if s, ok := seasonFolder(dirs[n-1]); ok {
			seasonDir = s
			if n > 1 {
				seriesDir = dirs[n-2]
			}
		} else if in.Siblings > 1 || looksLikeEpisode(base) {
			seriesDir = dirs[n-1]
		}
	}

	if parseEpisode(&r, base, seasonDir, seriesDir, in.Siblings) {
		r.Kind = meta.KindSeries
		// The name in the file (a release name, good for searching) first;
		// the series folder fills in what it lacks.
		if seriesDir != "" {
			t, y := titleYear(seriesDir)
			if r.Title == "" {
				r.Title = t
			}
			r.Year = first(r.Year, y)
		}
		r.Title = dropChannel(r.Title)
		if r.Title == "" {
			r.Kind = ""
			r.Confidence, r.Reason = 0, "an episode, but no series name in the file or its folders"
		}
		return withHints(r, in.NFO, lastDir(dirs))
	}

	// A movie: the file name, unless the folder says more.
	r.Kind = meta.KindMovie
	t, y := titleYear(base)
	if len(dirs) > 0 {
		dt, dy := titleYear(dirs[len(dirs)-1])
		if dt != "" && (t == "" || generic(t) || (y == 0 && dy != 0)) {
			t, y = dt, dy
			r.Reason = "title and year from the folder name"
		}
	}
	t = dropChannel(t)
	r.Title, r.Year = t, y
	switch {
	case t == "":
		r.Kind, r.Confidence, r.Reason = "", 0, "no title in the file or folder name"
	case y != 0:
		r.Confidence = 0.8
		if r.Reason == "" {
			r.Reason = "title and year from the file name"
		}
	default:
		r.Confidence, r.Reason = 0.5, "a title but no year"
	}
	return withHints(r, in.NFO, lastDir(dirs))
}

// channels are broadcasters whose name leads a release's title ("BBC The
// Nazis A Warning from History"); the title is what follows.
var channels = []string{"bbc", "pbs", "itv", "natgeo", "national geographic"}

// dropChannel drops a broadcaster's name from the start of a title, when
// words follow it.
func dropChannel(t string) string {
	low := strings.ToLower(t)
	for _, c := range channels {
		if rest, ok := strings.CutPrefix(low, c+" "); ok && strings.TrimSpace(rest) != "" {
			return strings.TrimSpace(t[len(c)+1:])
		}
	}
	return t
}

func lastDir(dirs []string) string {
	if len(dirs) == 0 {
		return ""
	}
	return dirs[len(dirs)-1]
}

// withHints applies the .nfo and lets hard hints decide. folder is the
// name of the file's folder.
func withHints(r Result, nfo, folder string) Result {
	if nfo != "" {
		// The .nfo's title and year win. A title that is the file name or
		// the folder's, or has brackets, is cleaned like a file name:
		// media servers write those there when they know nothing better
		// ("37 Days to war (BBC) (2014) (someone upl)", "Beauty and the
		// Beast - Heb"). Others are kept as written.
		fromNFO := false
		if m := reNFOTitle.FindStringSubmatch(nfo); m != nil && strings.TrimSpace(m[1]) != "" {
			t, y := html.UnescapeString(strings.TrimSpace(m[1])), 0
			switch {
			case t != r.Release && strings.HasPrefix(r.Release, t) && r.Title != "":
				// The start of the file name ("I.AM.A.KILLER.S01E01.WEBRip"
				// for I.AM.A.KILLER.S01E01.WEBRip.x264-eSc): the file's own
				// parse reads it better.
				t = ""
			case t == r.Release || (folder != "" && t == strings.TrimSpace(reEndYear.ReplaceAllString(folder, ""))) || strings.ContainsAny(t, "([{"):
				t, y = titleYear(t)
			}
			if t != "" {
				r.Title, fromNFO = t, true
				if y != 0 {
					r.Year = y
				}
			}
		}
		if m := reNFOYear.FindStringSubmatch(nfo); m != nil {
			r.Year, _ = strconv.Atoi(m[1])
		}
		if fromNFO && r.Kind != meta.KindSeries {
			r.Confidence, r.Reason = 0.6, "title from the .nfo"
			if r.Year != 0 {
				r.Confidence, r.Reason = 0.8, "title and year from the .nfo"
			}
		}
		if r.Kind == "" && r.Title != "" {
			r.Kind = meta.KindMovie
			if reNFOShow.MatchString(nfo) {
				r.Kind = meta.KindSeries
			}
		}
	}
	switch {
	case r.IMDb != "":
		r.Confidence, r.Reason = 1, "IMDb id "+r.IMDb+" given"
	case r.TMDB != 0:
		r.Confidence, r.Reason = 1, fmt.Sprintf("TMDB id %d given", r.TMDB)
	}
	return r
}

// hints finds hard ids in the path and the .nfo.
func hints(r *Result, p, nfo string) {
	if m := reIMDbTag.FindStringSubmatch(p); m != nil {
		r.IMDb = m[1]
	} else if m := reIMDb.FindString(p); m != "" {
		r.IMDb = m
	}
	if m := reTMDBTag.FindStringSubmatch(p); m != nil {
		r.TMDB, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if nfo == "" {
		return
	}
	if r.IMDb == "" {
		r.IMDb = reIMDb.FindString(nfo)
	}
	if r.TMDB == 0 {
		if m := reNFOTMDB.FindStringSubmatch(nfo); m != nil {
			for _, g := range []string{m[1], m[2], m[4]} {
				if g != "" {
					r.TMDB, _ = strconv.ParseInt(g, 10, 64)
					break
				}
			}
		}
	}
}

func seasonFolder(name string) (int, bool) {
	if reSpecials.MatchString(strings.TrimSpace(name)) {
		return 0, true
	}
	m := reSeasonDir.FindStringSubmatch(strings.TrimSpace(name))
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	return n, true
}

func looksLikeEpisode(base string) bool {
	return reSxE.MatchString(base) || reNxN.MatchString(base) || reSeasonEp.MatchString(base) || reOfN.MatchString(base) || reEpOnly.MatchString(base)
}

// parseEpisode finds season and episode numbers. The season comes from the
// file name, else the season folder, else 1 (files right under the series
// folder are season 1). Bare numbers count only inside a season folder or
// among several files, and not before a year.
func parseEpisode(r *Result, base string, seasonDir int, seriesDir string, siblings int) bool {
	clean := stripBrackets(base)
	season := seasonDir
	if season < 0 {
		season = 1
	}
	var at, end int
	var confidence float64
	var reason string
	fromFolder := false
	if m := reSxE.FindStringSubmatchIndex(clean); m != nil {
		r.Season = atoi(clean[m[2]:m[3]])
		r.Episode = atoi(clean[m[4]:m[5]])
		if m[6] >= 0 {
			r.EpisodeEnd = atoi(clean[m[6]:m[7]])
		}
		at, end, confidence, reason = m[0], m[1], 0.9, "season and episode in the name (S01E04)"
	} else if m := reSeasonEp.FindStringSubmatchIndex(clean); m != nil {
		r.Season, r.Episode = atoi(clean[m[2]:m[3]]), atoi(clean[m[4]:m[5]])
		at, end, confidence, reason = m[0], m[1], 0.9, "season and episode in the name"
	} else if m := reNxN.FindStringSubmatchIndex(clean); m != nil {
		r.Season, r.Episode = atoi(clean[m[2]:m[3]]), atoi(clean[m[4]:m[5]])
		at, end, confidence, reason = m[0], m[1], 0.85, "season and episode in the name (1x04)"
	} else if m := reOfN.FindStringSubmatchIndex(clean); m != nil && atoi(clean[m[2]:m[3]]) <= atoi(clean[m[4]:m[5]]) && atoi(clean[m[4]:m[5]]) > 1 {
		r.Season, r.Episode, r.Of = season, atoi(clean[m[2]:m[3]]), atoi(clean[m[4]:m[5]])
		at, end, confidence, reason = m[0], m[1], 0.85, fmt.Sprintf("episode %d of %d in the name", r.Episode, r.Of)
		fromFolder = seasonDir >= 0
	} else if m := reEpOnly.FindStringSubmatchIndex(clean); m != nil && (seasonDir >= 0 || seriesDir != "") {
		r.Season, r.Episode = season, atoi(clean[m[2]:m[3]])
		at, end, confidence, reason = m[0], m[1], 0.8, "episode number in the name, season from the folder"
		fromFolder = seasonDir >= 0
	} else if m := reLeadNum.FindStringSubmatchIndex(clean); m != nil && (seasonDir >= 0 || siblings > 1) && seriesDir != "" && !reWordYear.MatchString(clean[m[1]:]) {
		r.Season, r.Episode = season, atoi(clean[m[2]:m[3]])
		at, end, confidence, reason = m[0], m[1], 0.6, "a bare number among several files read as the episode"
		fromFolder = seasonDir >= 0
	} else {
		return false
	}
	if r.Episode < 1 || (r.EpisodeEnd != 0 && r.EpisodeEnd <= r.Episode) {
		r.EpisodeEnd = 0
		if r.Episode < 1 {
			return false
		}
	}
	if seasonDir < 0 && reason == "episode number in the name, season from the folder" {
		reason = "episode number in the name; files right under the series folder are season 1"
	}
	r.Confidence, r.Reason, r.SeasonFromFolder = confidence, reason, fromFolder
	// Before the marker: the series name; after it: the episode title.
	if t, y := titleYear(clean[:at]); t != "" {
		r.Title, r.Year = t, y
	}
	r.EpisodeTitle = cutAtTag(words(clean[end:]))
	// "S01E01.WEBRip.x264": no episode title ("…E08.Web" is one).
	if f := strings.Fields(r.EpisodeTitle); len(f) > 0 && tags[strings.ToLower(f[0])] && (len(f) > 1 || !wordTags[strings.ToLower(f[0])]) {
		r.EpisodeTitle = ""
	}
	return true
}

// titleYear reads "Title (Year)" or a release name "Title.Year.1080p…".
func titleYear(s string) (string, int) {
	// "(1970) Title …" or "[1985] Title": a year in brackets before the
	// title is a deliberate one; it wins over any later year (often an
	// upload's).
	if m := reLeadYear.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		rest := stripBrackets(strings.TrimSpace(s)[len(m[0]):])
		return cutAtTag(words(reParens.ReplaceAllString(rest, " "))), atoi(m[1])
	}
	s = stripBrackets(s)
	year := 0
	// The last plausible year that stands alone and is not the very first
	// word ("1917", "2001 A Space Odyssey").
	ms := reYear.FindAllStringIndex(s, -1)
	for i := len(ms) - 1; i >= 0; i-- {
		start, end := ms[i][0], ms[i][1]
		if !separator(s, start-1) || !separator(s, end) || strings.Trim(s[:start], " ._-([") == "" {
			continue
		}
		year = atoi(s[start:end])
		s = strings.TrimRight(s[:start], " ._-([")
		break
	}
	s = reParens.ReplaceAllString(s, " ")
	return cutAtTag(words(s)), year
}

// separator reports whether s[i] separates words; outside s counts too.
func separator(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return true
	}
	return strings.IndexByte(" ._-()[]", s[i]) >= 0
}

// words turns separators into spaces.
func words(s string) string {
	s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	s = reSpaces.ReplaceAllString(s, " ")
	return strings.Trim(s, " -:,")
}

// cutAtTag ends a title at the first release tag ("1080p", "BluRay", …).
// wordTags are tags that are also plain words: they end a title only when
// more of the release name follows ("The.Tangled.Web.mkv" keeps its Web,
// "Show.S01E01.WEB.x264" does not).
var wordTags = map[string]bool{
	"web": true, "complete": true, "proper": true, "extended": true, "limited": true, "internal": true,
	"remastered": true, "uncut": true, "unrated": true, "theatrical": true, "directors": true, "multi": true,
	"dual": true, "dubbed": true, "subbed": true, "english": true, "hebrew": true, "vision": true, "dolby": true,
}

func cutAtTag(s string) string {
	fields := strings.Fields(s)
	for i, f := range fields {
		low := strings.ToLower(strings.Trim(f, "-[]()"))
		if wordTags[low] && i == len(fields)-1 {
			continue
		}
		if i > 0 && (tags[low] || tags[strings.SplitN(low, "-", 2)[0]] && strings.Contains(low, "-")) {
			fields = fields[:i]
			break
		}
	}
	return strings.Trim(strings.Join(fields, " "), " -:,")
}

func hasTag(s string) bool {
	for _, f := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == '.' || r == ' ' || r == '_' }) {
		if tags[f] || tags[strings.SplitN(f, "-", 2)[0]] {
			return true
		}
	}
	return false
}

func stripBrackets(s string) string {
	return strings.TrimSpace(reBrackets.ReplaceAllString(s, " "))
}

// generic file names say nothing about the title.
func generic(t string) bool {
	switch strings.ToLower(t) {
	case "movie", "video", "film", "main", "feature", "title", "untitled":
		return true
	}
	return len([]rune(t)) <= 2
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func first(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}
