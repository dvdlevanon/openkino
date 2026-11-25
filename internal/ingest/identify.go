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

// ErrDropped means a person chose to keep the library's copy: the source
// went to the trash and the job is over.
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
	return fmt.Sprintf("%s (%s, %s)", what, m.By, m.Reason), nil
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
			return e.accept(ctx, md, c, p, ByHint, p.Reason, 1)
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
		d = match.Rules{}.Match(match.Query{Title: p.Title, Year: p.Year, Kind: p.Kind}, cands)
		if d.Best != nil && d.Confidence >= match.AutoAccept {
			return e.accept(ctx, md, *d.Best, p, ByAuto, d.Reason, d.Confidence)
		}
	} else {
		d.Reason = p.Reason
	}
	return e.askMatch(ctx, md, j, p, d)
}

var reDigitLetter = regexp.MustCompile(`(\d)(\pL)`)

// search finds candidates for a parsed name, more loosely until some come:
// the name as parsed; without its year (sometimes an upload's year); as a
// movie or a series, when the name said movie only because it has no
// episode marker (a miniseries in one file); with digits and letters
// apart ("48hrs"); then its title with words
// dropped from the end, down to two ("37 Days to war" finds "37 Days").
// The matcher still judges what comes, so a loose find is asked about,
// not taken.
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
	for w := strings.Fields(p.Title); len(w) > 2; {
		w = w[:len(w)-1]
		add(strings.Join(w, " "), loose)
	}
	for _, q := range queries {
		cands, err := md.Search(ctx, q)
		if err != nil && !errors.Is(err, provider.ErrNotFound) {
			return nil, err
		}
		if len(cands) > 0 {
			return cands, nil
		}
	}
	return nil, nil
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
	}
	return m, nil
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
	for i, r := range shown {
		lines = append(lines, fmt.Sprintf("  %d) %s (%s), %s; score %.2f", i+1, r.Candidate.Title, yearOr(r.Candidate.Year), r.Candidate.Kind, r.Score))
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
	if dir, ok := e.LibraryDir(m); ok {
		where, existing = "in the library at "+e.rel(dir), dir
	} else if other := e.otherJob(j); other != nil {
		where = "also job " + other.ID + " (" + other.Source.Path + ")"
	} else {
		return nil
	}
	if e.Ask == nil {
		return fmt.Errorf("%s is %s: run identify on a terminal to choose: %w", VideoID(m), where, ErrNeedsHuman)
	}
	lines := []string{"", fmt.Sprintf("%s (%s) is %s.", m.Title, VideoID(m), where)}
	if existing != "" {
		lines = append(lines, "  in the library: "+describeMeta(existing))
	}
	if r, err := e.Prober.Probe(ctx, e.abs(j.Source.Path)); err == nil {
		lines = append(lines, "  this file:      "+describeProbe(r, j.Source.SizeBytes))
	}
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
	return fmt.Sprintf("%dx%d %s %s, %s, audio: %s, subtitles: %s", p.Video.Width, p.Video.Height, p.Video.Codec, p.Video.HDR,
		diskspace.Human(uint64(p.SizeBytes)), strings.Join(audio, ", "), orNone(strings.Join(subs, ", ")))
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
	return fmt.Sprintf("%dx%d %s %s, %s, audio: %s, subtitles inside: %s", r.Video.Width, r.Video.Height, r.Video.Codec, r.Video.HDR,
		diskspace.Human(uint64(size)), strings.Join(audio, ", "), orNone(strings.Join(subs, ", ")))
}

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
