package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dvdlevanon/openkino/internal/brain/match"
	"github.com/dvdlevanon/openkino/internal/brain/nameparse"
	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/tool/diskspace"
	"github.com/dvdlevanon/openkino/internal/tool/hasher"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

// Who decided a match.
const (
	ByHint  = "hint"
	ByAuto  = "auto"
	ByHuman = "human"
)

// ErrDropped means the job is over without a title: a person chose to
// keep the library's copy (the source went to the trash), or the file is
// not a title of its own.
var ErrDropped = errors.New("dropped")

// VideoID is the id of the video a match is: the movie's, or the episode's.
func VideoID(m *job.Match) string {
	if m.Kind == meta.KindSeries {
		return ids.Episode(m.ID, m.Season, m.Episode)
	}
	return m.ID
}

// Identify works out what a job's video is: hard hints first (an IMDb or
// TMDB id in the name or .nfo), then the name searched with the metadata
// providers and judged by the Matcher. An unclear match is asked on the
// terminal, or left for a person (ErrNeedsHuman). A match a person made
// (resolve) is kept. Then, if the title is already in the library, it asks
// which copy to keep.
func (e *Env) Identify(ctx context.Context, j *job.Job) (string, error) {
	// A job an older scan made for what is not a title (an extra in
	// Featurettes/, a temporary file) ends here; the file goes with the
	// rest of its release.
	if why := notTitle(strings.TrimPrefix(j.Source.Path, "raw/"), true, j.Source.SizeBytes); why != "" {
		return "", fmt.Errorf("not a title of its own: %s; it goes to the trash with its release: %w", why, ErrDropped)
	}
	shared := 0
	if j.Match == nil || j.Match.By != ByHuman {
		m, err := e.match(ctx, j)
		if err != nil {
			return "", err
		}
		fillOKID(m, j)
		j.Match = m
		if err := j.Save(); err != nil {
			return "", err
		}
		if m.By == ByHuman && m.Kind == meta.KindSeries {
			// A person just chose the series: the show's other episodes
			// waiting in raw/ are not asked again.
			if shared, err = e.shareSeries(j, m); err != nil {
				return "", err
			}
		}
	}
	if err := e.checkDuplicate(ctx, j); err != nil {
		return "", err
	}
	m := j.Match
	what := fmt.Sprintf("%s (%d) %s", m.Title, m.Year, m.ID)
	if m.Kind == meta.KindSeries {
		what = fmt.Sprintf("%s S%02dE%02d %s", m.Title, m.Season, m.Episode, VideoID(m))
	}
	if m.Replace {
		what += ", replacing the library's copy"
	}
	msg := fmt.Sprintf("%s (%s, %s)", what, m.By, m.Reason)
	if shared > 0 {
		msg += fmt.Sprintf("; the same series for %d more episode(s) of it in raw/", shared)
	}
	return msg, nil
}

// showKey groups the episodes of one show in raw/: the same title and
// year in the name, under the same folder of raw/ (a show's folder, its
// seasons inside). "" when the name has no title or no episode number.
func showKey(j *job.Job, p nameparse.Result) string {
	if p.Title == "" || p.Episode < 1 {
		return ""
	}
	top := "" // loose files in raw/ itself
	if dir, _, ok := strings.Cut(strings.TrimPrefix(j.Source.Path, "raw/"), "/"); ok {
		top = dir
	}
	return fmt.Sprintf("%s\x00%s\x00%d", top, strings.ToLower(p.Title), p.Year)
}

// shareSeries gives the series a person chose for j to the other waiting
// jobs of the same show (showKey), each with its own season and episode,
// as chosen by a person: identify then takes them without asking. A job
// another process holds is left alone. It returns how many it gave.
func (e *Env) shareSeries(j *job.Job, m *job.Match) (int, error) {
	jp := e.parse(j)
	key := showKey(j, jp)
	if key == "" {
		return 0, nil
	}
	all, err := e.Jobs()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, o := range all {
		if o.ID == j.ID || !waitsForMatch(o) {
			continue
		}
		p := e.parse(o)
		if showKey(o, p) != key {
			continue
		}
		unlock, err := job.Lock(o.Dir())
		if err != nil {
			continue
		}
		o, err := job.Load(o.Dir(), job.Options{Now: e.Now}) // fresh, now that it is ours
		if err == nil && waitsForMatch(o) {
			om := *m
			om.Season, om.Episode, om.Replace = p.Season, p.Episode, false
			if p.SeasonFromFolder && jp.SeasonFromFolder && p.Season == jp.Season {
				om.Season = m.Season // the folder's season, as read for j ("Season 00" as 1)
			}
			om.Reason = "a person chose the series for " + j.Source.Path
			o.Match, o.Status = &om, job.StatusActive
			if err = o.Save(); err == nil {
				n++
			}
		}
		_ = unlock()
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// waitsForMatch: a job identify has not done, and no person has matched.
func waitsForMatch(j *job.Job) bool {
	return (j.Status == job.StatusActive || j.Status == job.StatusNeedsHuman) &&
		!j.Done(job.StepIdentify) && (j.Match == nil || j.Match.By != ByHuman)
}

func (e *Env) parse(j *job.Job) nameparse.Result {
	rel := strings.TrimPrefix(j.Source.Path, "raw/")
	nfo := ""
	for _, x := range j.Source.Extras {
		if strings.EqualFold(filepath.Ext(x), ".nfo") {
			if b, err := os.ReadFile(e.abs(x)); err == nil {
				nfo = string(b)
				break
			}
		}
	}
	return nameparse.Rules{}.Parse(nameparse.Input{Path: rel, NFO: nfo, Siblings: j.Source.Siblings})
}

func (e *Env) match(ctx context.Context, j *job.Job) (*job.Match, error) {
	p := e.parse(j)
	set, err := e.Providers(ctx, provider.CapMetadata)
	if err != nil {
		return nil, err
	}
	md := set.Metadata

	// Hard hints decide.
	if p.IMDb != "" || p.TMDB != 0 {
		hint := meta.IDs{IMDb: p.IMDb, TMDB: p.TMDB}
		kind := p.Kind
		switch {
		case p.IMDb == "" && kind == "":
			kind = meta.KindMovie // a TMDB id needs a kind
		case p.IMDb != "" && kind == meta.KindMovie:
			kind = "" // "movie" only means no episode marker: an IMDb id knows
		}
		c, err := md.Lookup(ctx, hint, kind)
		if err == nil {
			doubt, byLength, err := e.hintDoubt(ctx, md, j, c)
			if err != nil {
				return nil, err
			}
			if doubt == "" {
				return e.accept(ctx, md, c, p, ByHint, p.Reason, 1)
			}
			return e.askDoubt(ctx, md, j, c, p, doubt, byLength)
		}
		if !errors.Is(err, provider.ErrNotFound) {
			return nil, err
		}
		p.Reason = fmt.Sprintf("the id in the name (%s) is not known to the metadata providers", hintText(hint))
	}

	var d match.Decision
	if p.Title != "" {
		cands, err := search(ctx, md, p)
		if err != nil {
			return nil, err
		}
		q := match.Query{Title: p.Title, Year: p.Year, Kind: p.Kind,
			Season: p.Season, Episode: p.Episode, EpisodeTitle: p.EpisodeTitle, Of: p.Of}
		d = match.Rules{}.Match(q, cands)
		if d.Best == nil || d.Confidence < match.AutoAccept {
			if d, err = e.confirm(ctx, md, q, d); err != nil {
				return nil, err
			}
		}
		if d.Best != nil && d.Confidence >= match.AutoAccept {
			return e.accept(ctx, md, *d.Best, p, ByAuto, d.Reason, d.Confidence)
		}
	} else {
		d.Reason = p.Reason
	}
	return e.askMatch(ctx, md, j, p, d)
}

// confirmLimit is how many candidate series identify looks up to check
// what a name says about its episode.
const confirmLimit = 5

// confirm checks an unclear series match against what the name says about
// its episode ("S01E01 Open Government", "2of3"): it looks up the episode
// in the closest candidates and lets the Matcher judge again.
func (e *Env) confirm(ctx context.Context, md provider.MetadataProvider, q match.Query, d match.Decision) (match.Decision, error) {
	idx := match.ConfirmCandidates(q, d, confirmLimit)
	if len(idx) == 0 {
		return d, nil
	}
	langs := []string{"en"}
	for _, l := range e.Cfg.MetadataLangs {
		if !contains(langs, l) {
			langs = append(langs, l)
		}
	}
	facts := map[int]match.Facts{}
	for _, i := range idx {
		f, err := episodeFacts(ctx, md, d.Ranked[i].Candidate.IDs, q, langs)
		if err != nil {
			return d, err
		}
		facts[i] = f
	}
	return match.Rules{}.Confirm(q, d, facts), nil
}

// episodeFacts are what the provider says about a series at the name's
// season and episode: the episode's titles, and how many episodes the
// season has when the name says how many there are.
func episodeFacts(ctx context.Context, md provider.MetadataProvider, series meta.IDs, q match.Query, langs []string) (match.Facts, error) {
	f := match.Facts{Known: true}
	if q.Of > 0 {
		t, err := md.Title(ctx, series, meta.KindSeries, nil)
		switch {
		case errors.Is(err, provider.ErrNotFound):
			return match.Facts{}, nil
		case err != nil:
			return match.Facts{}, err
		}
		for _, s := range t.Seasons {
			if s.Number == q.Season {
				f.SeasonEpisodes = s.Episodes
			}
		}
	}
	ep, err := md.Episode(ctx, series, q.Season, q.Episode, langs)
	switch {
	case errors.Is(err, provider.ErrNotFound):
		return f, nil // the series has no such episode
	case err != nil:
		return match.Facts{}, err
	}
	f.HasEpisode = true
	for _, t := range ep.Text {
		if t.Title != "" {
			f.EpisodeTitles = append(f.EpisodeTitles, t.Title)
		}
	}
	return f, nil
}

// Below clipMinutes a file's length says nothing about which title it is.
const clipMinutes = 10

// hintDoubt says why the title a movie's id leads to may not be the file,
// "" when nothing speaks against it. Media servers put ids in folder names
// and .nfo files from their own guess, and guess wrong: "After Hours
// (2024) [imdbid-…]" around "[1985] After Hours.avi", a 44-minute
// documentary's id around the 152-minute film. Doubts: the file's own
// name has a year more than one off the title's; the file's length is far
// from the title's runtime (more than 25 minutes and 30%; extended cuts
// stay within that). byLength tells which.
func (e *Env) hintDoubt(ctx context.Context, md provider.MetadataProvider, j *job.Job, c provider.Candidate) (doubt string, byLength bool, err error) {
	if c.Kind != meta.KindMovie {
		return "", false, nil
	}
	label := fmt.Sprintf("%s (%s)", c.Title, yearOr(c.Year))
	fp := nameparse.Rules{}.Parse(nameparse.Input{Path: filepath.Base(j.Source.Path)})
	if fp.Year != 0 && c.Year != 0 && (fp.Year-c.Year > 1 || c.Year-fp.Year > 1) {
		return fmt.Sprintf("the id in the folder or .nfo is %s, but the file name says %d", label, fp.Year), false, nil
	}
	r, err := e.Prober.Probe(ctx, e.abs(j.Source.Path))
	if err != nil {
		return "", false, nil //nolint:nilerr // an unreadable file is probe's to report; the length just cannot be checked
	}
	file := int((r.DurationMS + 30000) / 60000)
	if file < clipMinutes {
		return "", false, nil
	}
	t, err := md.Title(ctx, c.IDs, c.Kind, nil)
	if errors.Is(err, provider.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if t.RuntimeMin <= 0 {
		return "", false, nil
	}
	diff := file - t.RuntimeMin
	if diff < 0 {
		diff = -diff
	}
	if diff > 25 && diff*100 > 30*max(file, t.RuntimeMin) {
		return fmt.Sprintf("the id in the folder or .nfo is %s, %d min long, but the file is %d min", label, t.RuntimeMin, file), true, nil
	}
	return "", false, nil
}

// askDoubt asks about a movie whose id is in doubt: the id's title, and
// what the file's own name finds. A year alone is no reason to ask when
// nothing the file's name finds fits it better than the id's title (the
// year in a file name is often wrong); a length that does not fit is (half
// a film, a documentary's id).
func (e *Env) askDoubt(ctx context.Context, md provider.MetadataProvider, j *job.Job, c provider.Candidate, p nameparse.Result, doubt string, byLength bool) (*job.Match, error) {
	fp := nameparse.Rules{}.Parse(nameparse.Input{Path: filepath.Base(j.Source.Path)})
	pool := []provider.Candidate{c}
	if fp.Title != "" {
		found, err := search(ctx, md, fp)
		if err != nil {
			return nil, err
		}
		for _, f := range found {
			if f.IDs.TMDB != c.IDs.TMDB || f.Kind != c.Kind {
				pool = append(pool, f)
			}
		}
	}
	d := match.Rules{}.Match(match.Query{Title: fp.Title, Year: fp.Year, Kind: fp.Kind}, pool)
	if !byLength && !betterThan(d.Ranked, c) {
		return e.accept(ctx, md, c, p, ByHint, p.Reason+"; "+doubt+", and nothing fits that better", 1)
	}
	d.Reason = doubt
	return e.askMatch(ctx, md, j, fp, d)
}

// betterThan reports whether a candidate other than c scores above it.
func betterThan(ranked []match.Scored, c provider.Candidate) bool {
	best, own := 0.0, 0.0
	for _, r := range ranked {
		if r.Candidate.IDs.TMDB == c.IDs.TMDB && r.Candidate.Kind == c.Kind {
			own = max(own, r.Score)
		} else {
			best = max(best, r.Score)
		}
	}
	return best > own
}

var reDigitLetter = regexp.MustCompile(`(\d)(\pL)`)

// minWord is the shortest word search looks up on its own. Hebrew and
// Arabic are written mostly without vowels, so their words are shorter:
// "וחצי" (four letters) is as telling as "Dangerous".
const minWord, minWordAbjad = 5, 4

func longWord(w string) bool {
	n := minWord
	for _, r := range w {
		if unicode.In(r, unicode.Hebrew, unicode.Arabic) {
			n = minWordAbjad
			break
		}
	}
	return utf8.RuneCountInString(w) >= n
}

// search finds candidates for a parsed name, more loosely until one is
// clear: the name as parsed; without its year (sometimes an upload's or a
// media server's guess); as a movie or a series, when the name said movie
// only because it has no episode marker (a miniseries in one file); with
// digits and letters apart ("48hrs"); its title with words dropped from
// the end, down to two ("37 Days to war" finds "37 Days"); then from the
// start ("BS1 Before Sunrise" finds "Before Sunrise"); then, with a year,
// each word on its own (a misspelt word hides the title). What each query
// finds is pooled, so junk a strict query finds does not stop the looser
// ones. The matcher still judges the pool, so a loose find is asked
// about, not taken.
func search(ctx context.Context, md provider.MetadataProvider, p nameparse.Result) ([]provider.Candidate, error) {
	var queries []provider.Query
	add := func(title, kind string) {
		queries = append(queries, provider.Query{Title: title, Year: p.Year, Kind: kind})
		if p.Year != 0 {
			queries = append(queries, provider.Query{Title: title, Kind: kind})
		}
	}
	add(p.Title, p.Kind)
	loose := p.Kind
	if p.Kind == meta.KindMovie {
		loose = ""
		add(p.Title, loose)
	}
	if split := reDigitLetter.ReplaceAllString(p.Title, "$1 $2"); split != p.Title {
		add(split, loose) // "48hrs" is "48 Hrs."
	}
	words := strings.Fields(p.Title)
	for w := words; len(w) > 2; {
		w = w[:len(w)-1]
		add(strings.Join(w, " "), loose)
	}
	for w := words; len(w) > 2; {
		w = w[1:]
		add(strings.Join(w, " "), loose)
	}
	// Each word on its own, with the year only: a misspelt word finds
	// nothing, and TMDB does not forgive it ("Dangerous Liazons", or
	// "Stoerste" for "største"); the other word, narrowed by the year,
	// finds it. Short words ("the", "den") find too much.
	if p.Year != 0 && len(words) > 1 {
		for _, w := range words {
			if longWord(w) {
				queries = append(queries, provider.Query{Title: w, Year: p.Year, Kind: loose})
			}
		}
	}
	q := match.Query{Title: p.Title, Year: p.Year, Kind: p.Kind}
	var pool []provider.Candidate
	seen := map[string]bool{}
	for _, sq := range queries {
		cands, err := md.Search(ctx, sq)
		if err != nil && !errors.Is(err, provider.ErrNotFound) {
			return nil, err
		}
		added := false
		for _, c := range cands {
			key := fmt.Sprintf("%s %s %d %s %d", c.Provider, c.Kind, c.IDs.TMDB, c.IDs.IMDb, c.Year)
			if c.IDs.TMDB == 0 && c.IDs.IMDb == "" {
				key += " " + c.Title
			}
			if !seen[key] {
				seen[key], added = true, true
				pool = append(pool, c)
			}
		}
		if d := (match.Rules{}).Match(q, pool); added && d.Best != nil && d.Confidence >= match.AutoAccept {
			break
		}
	}
	return pool, nil
}

func hintText(x meta.IDs) string {
	if x.IMDb != "" {
		return x.IMDb
	}
	return fmt.Sprintf("tmdb-%d", x.TMDB)
}

// accept turns a candidate into a match, looking up its IMDb id if the
// search did not give one. No IMDb id: the ok- id of the source's hash.
func (e *Env) accept(ctx context.Context, md provider.MetadataProvider, c provider.Candidate, p nameparse.Result, by, reason string, confidence float64) (*job.Match, error) {
	if c.IDs.IMDb == "" && c.IDs.TMDB != 0 {
		full, err := md.Lookup(ctx, meta.IDs{TMDB: c.IDs.TMDB}, c.Kind)
		if err != nil && !errors.Is(err, provider.ErrNotFound) {
			return nil, err
		}
		if err == nil {
			c.IDs.IMDb = full.IDs.IMDb
		}
	}
	m := &job.Match{Kind: c.Kind, IDs: c.IDs, Title: c.Title, Year: c.Year, Confidence: confidence, Reason: reason, By: by}
	m.ID = c.IDs.IMDb
	if !ids.IsIMDbTitle(m.ID) {
		m.ID = "" // filled by the caller with the ok- id
	}
	if m.Kind == meta.KindSeries {
		m.Season, m.Episode = p.Season, p.Episode
		if m.Episode < 1 {
			return nil, fmt.Errorf("%s is a series, but the name has no episode number: %w", c.Title, ErrFatal)
		}
		if p.Season == 0 && p.SeasonFromFolder {
			specials, err := hasSpecials(ctx, md, c.IDs)
			if err != nil {
				return nil, err
			}
			if !specials {
				m.Season = 1
				m.Reason += "; the series has no specials, so the Season 00 folder is season 1"
			}
		}
	}
	return m, nil
}

// hasSpecials reports whether a series has episodes in season 0. One the
// provider does not know is taken to have them (the folder is kept).
func hasSpecials(ctx context.Context, md provider.MetadataProvider, series meta.IDs) (bool, error) {
	t, err := md.Title(ctx, series, meta.KindSeries, nil)
	if errors.Is(err, provider.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	for _, s := range t.Seasons {
		if s.Number == 0 && s.Episodes > 0 {
			return true, nil
		}
	}
	return false, nil
}

// reIMDbID finds an IMDb title id in an answer: "tt0065462", or a link
// such as https://www.imdb.com/title/tt0065462/.
var reIMDbID = regexp.MustCompile(`tt\d{7,10}`)

// askMatch asks a person to choose, or gives up with ErrNeedsHuman.
func (e *Env) askMatch(ctx context.Context, md provider.MetadataProvider, j *job.Job, p nameparse.Result, d match.Decision) (*job.Match, error) {
	if e.Ask == nil {
		return nil, fmt.Errorf("%s: no clear match: %s: %w", j.Source.ReleaseName, d.Reason, ErrNeedsHuman)
	}
	lines := []string{"", fmt.Sprintf("Which title is %s?", j.Source.Path)}
	if p.Title != "" {
		lines = append(lines, fmt.Sprintf("  The name says: %q %s", p.Title, yearText(p.Year)))
	}
	lines = append(lines, "  "+d.Reason)
	shown := d.Ranked[:min(len(d.Ranked), 8)]
	same := map[string]int{} // candidates that read alike get a line of their story
	label := func(c provider.Candidate) string { return fmt.Sprintf("%s (%s), %s", c.Title, yearOr(c.Year), c.Kind) }
	for _, r := range shown {
		same[label(r.Candidate)]++
	}
	for i, r := range shown {
		line := fmt.Sprintf("  %d) %s; score %.2f", i+1, label(r.Candidate), r.Score)
		if same[label(r.Candidate)] > 1 {
			line += ": " + orNone(clip(r.Candidate.Overview, 70))
		}
		lines = append(lines, line)
	}
	lines = append(lines,
		"  tt…) an IMDb id, or its IMDb link",
		"  n) it is not on IMDb: keep it under its own id ("+hasher.OKID(j.Source.OSHash)+")",
		"  f) put it aside in failed/ to look into later (its files go with it)",
		"  s) skip it for now")
	for range 5 {
		ans, err := e.Ask.Ask(ctx, lines, "choice: ")
		if err != nil {
			return nil, err
		}
		ans = strings.TrimSpace(strings.ToLower(ans))
		if id := reIMDbID.FindString(ans); id != "" {
			ans = id // a URL, or a sentence with the id in it
		}
		switch {
		case ans == "" || ans == "s":
			return nil, fmt.Errorf("skipped: %s: %w", d.Reason, ErrNeedsHuman)
		case ans == "f":
			return nil, fmt.Errorf("put aside to look into later: %s; to bring it back: openkino resolve %s <imdb id | none>: %w", d.Reason, j.ID, ErrFatal)
		case ans == "n":
			if p.Title == "" {
				lines[0] = "That needs a title from the name; choose another answer."
				continue
			}
			kind := p.Kind
			if kind == "" {
				kind = meta.KindMovie
			}
			m := &job.Match{Kind: kind, Title: p.Title, Year: p.Year, Season: p.Season, Episode: p.Episode,
				Confidence: 1, Reason: "not on IMDb, a person said", By: ByHuman}
			return m, nil
		case ids.IsIMDbTitle(ans):
			c, err := md.Lookup(ctx, meta.IDs{IMDb: ans}, "") // the id says what it is
			if err != nil {
				lines[0] = fmt.Sprintf("%s: %v", ans, err)
				continue
			}
			return e.human(ctx, md, c, p)
		default:
			n, err := strconv.Atoi(ans)
			if err != nil || n < 1 || n > len(shown) {
				lines[0] = fmt.Sprintf("%q is not one of the answers.", ans)
				continue
			}
			return e.human(ctx, md, shown[n-1].Candidate, p)
		}
	}
	return nil, fmt.Errorf("no answer: %w", ErrNeedsHuman)
}

func (e *Env) human(ctx context.Context, md provider.MetadataProvider, c provider.Candidate, p nameparse.Result) (*job.Match, error) {
	if c.Kind == meta.KindSeries && p.Episode < 1 {
		// A series chosen for a file whose name has no episode number (a
		// miniseries, say): which episode it is.
		lines := []string{fmt.Sprintf("%s is a series. Which episode is this file?", c.Title)}
		for range 5 {
			ans, err := e.Ask.Ask(ctx, lines, "episode (4, s01e04 or 1x04; empty to skip): ")
			if err != nil {
				return nil, err
			}
			ans = strings.TrimSpace(ans)
			if ans == "" {
				return nil, fmt.Errorf("skipped: %s is a series and no episode was given: %w", c.Title, ErrNeedsHuman)
			}
			if season, ep, ok := episodeAnswer(ans); ok {
				p.Season, p.Episode = season, ep
				break
			}
			lines[0] = fmt.Sprintf("%q is not an episode: a number (4), or s01e04 or 1x04.", ans)
		}
		if p.Episode < 1 {
			return nil, fmt.Errorf("no episode given for %s: %w", c.Title, ErrNeedsHuman)
		}
	}
	return e.accept(ctx, md, c, p, ByHuman, "a person chose it", 1)
}

var reEpisodeAnswer = regexp.MustCompile(`(?i)^(?:s(\d{1,2})\s*e|(\d{1,2})x)?(\d{1,3})$`)

// episodeAnswer reads "4" (season 1), "s01e04" or "1x04".
func episodeAnswer(s string) (season, episode int, ok bool) {
	m := reEpisodeAnswer.FindStringSubmatch(strings.ReplaceAll(s, " ", ""))
	if m == nil {
		return 0, 0, false
	}
	season = 1
	if m[1] != "" {
		season, _ = strconv.Atoi(m[1])
	} else if m[2] != "" {
		season, _ = strconv.Atoi(m[2])
	}
	episode, _ = strconv.Atoi(m[3])
	return season, episode, episode > 0
}

func yearText(y int) string {
	if y == 0 {
		return "(no year)"
	}
	return fmt.Sprintf("(%d)", y)
}

func yearOr(y int) string {
	if y == 0 {
		return "no year"
	}
	return strconv.Itoa(y)
}

// fillOKID gives a match with no IMDb id its ok- id: a movie's comes from
// its source file's hash; the episodes of a series share one, from the
// series' name, so they land in the same folder.
func fillOKID(m *job.Match, j *job.Job) {
	if m.ID != "" {
		return
	}
	m.ID = hasher.OKID(j.Source.OSHash)
	if m.Kind == meta.KindSeries {
		m.ID = okID("series:" + strings.ToLower(m.Title))
		if m.IDs.TMDB != 0 {
			m.ID = okID(fmt.Sprintf("tmdb-tv:%d", m.IDs.TMDB))
		}
	}
}

// okID is a stable ok- id derived from a key.
func okID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "ok-" + hex.EncodeToString(sum[:8])
}

// LibraryDir finds the library folder of a video: library/movies/<slug>
// or the episode's folder in its series. The folder is found by the id at
// the end of the slug.
func (e *Env) LibraryDir(m *job.Match) (string, bool) {
	if m.Kind == meta.KindSeries {
		series, ok := findSlugDir(e.L.Series(), m.ID)
		if !ok {
			return "", false
		}
		dir := filepath.Join(series, fmt.Sprintf("s%02d", m.Season), fmt.Sprintf("e%02d", m.Episode))
		_, err := os.Stat(filepath.Join(dir, meta.FileName))
		return dir, err == nil
	}
	return findSlugDir(e.L.Movies(), m.ID)
}

func findSlugDir(parent, id string) (string, bool) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return "", false
	}
	for _, ent := range entries {
		if ent.IsDir() && strings.HasSuffix(ent.Name(), "-"+id) {
			return filepath.Join(parent, ent.Name()), true
		}
	}
	return "", false
}

// checkDuplicate asks what to do when the video is already in the library
// or another job is the same video.
func (e *Env) checkDuplicate(ctx context.Context, j *job.Job) error {
	m := j.Match
	if m.Replace {
		return nil
	}
	where := ""
	var existing string
	var other *job.Job
	if dir, ok := e.LibraryDir(m); ok {
		where, existing = "in the library at "+e.rel(dir), dir
	} else if other = e.otherJob(j); other != nil {
		where = "also job " + other.ID + " (" + other.Source.Path + ")"
	} else {
		return nil
	}
	if e.Ask == nil {
		return fmt.Errorf("%s is %s: run identify on a terminal to choose: %w", VideoID(m), where, ErrNeedsHuman)
	}
	lines := []string{"", fmt.Sprintf("%s (%s) is %s.", m.Title, VideoID(m), where)}
	// Both copies side by side, so the choice can be made on what they are.
	switch {
	case existing != "":
		lines = append(lines, "  in the library: "+describeMeta(existing))
	case other != nil:
		lines = append(lines, "  the other file: "+e.describeFile(ctx, other.Source.Path, other.Source.SizeBytes))
	}
	lines = append(lines, "  this file:      "+e.describeFile(ctx, j.Source.Path, j.Source.SizeBytes))
	lines = append(lines,
		"  k) keep the one already there (this file goes to the trash)",
		"  r) replace it with this file",
		"  s) skip for now")
	for range 5 {
		ans, err := e.Ask.Ask(ctx, lines, "choice: ")
		if err != nil {
			return err
		}
		switch strings.TrimSpace(strings.ToLower(ans)) {
		case "k":
			for _, p := range append([]string{j.Source.Path}, j.Source.Extras...) {
				if _, err := e.blob.Trash(p); err != nil {
					return err
				}
			}
			return fmt.Errorf("kept the copy %s: %w", where, ErrDropped)
		case "r":
			m.Replace = true
			return j.Save()
		case "", "s":
			return fmt.Errorf("%s is %s: %w", VideoID(m), where, ErrNeedsHuman)
		}
	}
	return fmt.Errorf("no answer: %w", ErrNeedsHuman)
}

// otherJob is another job already identified as the same video.
func (e *Env) otherJob(j *job.Job) *job.Job {
	all, err := e.Jobs()
	if err != nil {
		return nil
	}
	for _, o := range all {
		if o.ID != j.ID && o.Match != nil && o.Done(job.StepIdentify) && VideoID(o.Match) == VideoID(j.Match) {
			return o
		}
	}
	return nil
}

func describeMeta(dir string) string {
	d, err := meta.Load(filepath.Join(dir, meta.FileName))
	if err != nil {
		return "(unreadable meta.json: " + err.Error() + ")"
	}
	var v *meta.Video
	switch x := d.(type) {
	case *meta.Movie:
		v = x.Video
	case *meta.Episode:
		v = x.Video
	}
	if v == nil || v.Probe == nil {
		return "(no video details)"
	}
	p := v.Probe
	var audio []string
	for _, a := range p.Audio {
		audio = append(audio, fmt.Sprintf("%s %dch", orUnknown(a.Language), a.Channels))
	}
	var subs []string
	for _, s := range v.Subtitles {
		if !contains(subs, s.Language) {
			subs = append(subs, s.Language)
		}
	}
	return fmt.Sprintf("%dx%d %s %s, %s, %s, audio: %s, subtitles: %s", p.Video.Width, p.Video.Height, p.Video.Codec, p.Video.HDR,
		minutes(p.DurationMS), diskspace.Human(uint64(p.SizeBytes)), strings.Join(audio, ", "), orNone(strings.Join(subs, ", ")))
}

// describeFile describes a source file for a person choosing between
// copies: what probe says, else its name and size.
func (e *Env) describeFile(ctx context.Context, rel string, size int64) string {
	r, err := e.Prober.Probe(ctx, e.abs(rel))
	if err != nil {
		return fmt.Sprintf("%s, %s (could not read it: %v)", filepath.Base(rel), diskspace.Human(uint64(size)), err)
	}
	return describeProbe(r, size) + ", " + filepath.Base(rel)
}

func describeProbe(r *probe.Result, size int64) string {
	var audio []string
	for _, a := range r.Audio {
		audio = append(audio, fmt.Sprintf("%s %dch", orUnknown(a.Language), a.Channels))
	}
	var subs []string
	for _, s := range r.Subtitles {
		if s.Text {
			subs = append(subs, orUnknown(s.Language))
		}
	}
	return fmt.Sprintf("%dx%d %s %s, %s, %s, audio: %s, subtitles inside: %s", r.Video.Width, r.Video.Height, r.Video.Codec, r.Video.HDR,
		minutes(r.DurationMS), diskspace.Human(uint64(size)), strings.Join(audio, ", "), orNone(strings.Join(subs, ", ")))
}

// clip shortens s to about n characters, at a word.
func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	cut := string(r[:n])
	if i := strings.LastIndexByte(cut, ' '); i > n/2 {
		cut = cut[:i]
	}
	return cut + "…"
}

// minutes is a duration as "122 min".
func minutes(ms int64) string { return fmt.Sprintf("%d min", (ms+30000)/60000) }

func orUnknown(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
