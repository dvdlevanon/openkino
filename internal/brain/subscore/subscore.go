// Package subscore is the SubtitleScorer brain: it ranks a video's
// subtitle candidates so the best one per language becomes the default.
// A match on the original source's file hash wins outright; otherwise the
// score weighs how alike the release names are, whether the frame rates
// agree, how well the last cue fits the video's length, and popularity.
//
// Rules is the first implementation, behind the Scorer interface.
package subscore

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
)

// Video is what the scorer knows about the video.
type Video struct {
	ReleaseName string  // of the original source
	FPS         float64 // 0 if unknown
	DurationMS  int64
}

// Candidate is one subtitle candidate.
type Candidate struct {
	File        string // identifies it, e.g. subs/he.opensubtitles-101.vtt
	Language    string
	Source      string // embedded, loose, opensubtitles
	ReleaseName string // what it was made for; "" if unknown
	FPS         float64
	Downloads   int
	HashMatch   bool
	LastCueMS   int64 // end of the last cue, 0 if unknown
}

// Ranked is a candidate with its score (0 to 1) and why.
type Ranked struct {
	Candidate
	Score  float64
	Reason string
}

// Scorer is the SubtitleScorer brain.
type Scorer interface {
	// Rank scores every candidate and returns them best first.
	Rank(v Video, candidates []Candidate) []Ranked
}

// Rules scores with fixed weights.
type Rules struct{}

var _ Scorer = Rules{}

// Weights of the parts of a score without a hash match.
const (
	wRelease  = 0.40
	wFPS      = 0.20
	wDuration = 0.25
	wPopular  = 0.15
	// unknown is the part score when there is nothing to compare.
	unknown = 0.5
)

// Rank implements Scorer.
func (Rules) Rank(v Video, candidates []Candidate) []Ranked {
	maxDownloads := 0
	for _, c := range candidates {
		maxDownloads = max(maxDownloads, c.Downloads)
	}
	out := make([]Ranked, len(candidates))
	for i, c := range candidates {
		out[i] = score(v, c, maxDownloads)
	}
	slices.SortStableFunc(out, func(a, b Ranked) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(b.Downloads, a.Downloads), strings.Compare(a.File, b.File))
	})
	return out
}

// Best returns the best candidate in a language from Rank's result.
func Best(ranked []Ranked, language string) (Ranked, bool) {
	for _, r := range ranked {
		if r.Language == language {
			return r, true
		}
	}
	return Ranked{}, false
}

func score(v Video, c Candidate, maxDownloads int) Ranked {
	if c.HashMatch {
		return Ranked{Candidate: c, Score: 1, Reason: "matches the source file's hash"}
	}
	var why []string

	release := unknown
	switch {
	case c.Source == "embedded":
		release = 1
		why = append(why, "from the source file itself")
	case c.ReleaseName != "" && v.ReleaseName != "":
		release = ReleaseSimilarity(v.ReleaseName, c.ReleaseName)
		why = append(why, fmt.Sprintf("release %.0f%% alike", release*100))
	default:
		why = append(why, "release unknown")
	}

	fps := unknown
	switch {
	case c.Source == "embedded":
		fps = 1
	case c.FPS > 0 && v.FPS > 0 && math.Abs(c.FPS-v.FPS) < 0.01:
		fps = 1
		why = append(why, "same frame rate")
	case c.FPS > 0 && v.FPS > 0:
		fps = 0
		why = append(why, fmt.Sprintf("made for %.3g fps, the video is %.3g", c.FPS, v.FPS))
	}

	duration := unknown
	if c.LastCueMS > 0 && v.DurationMS > 0 {
		duration = durationFit(c.LastCueMS, v.DurationMS)
		ratio := float64(c.LastCueMS) / float64(v.DurationMS)
		switch {
		case c.LastCueMS > v.DurationMS+30_000:
			why = append(why, fmt.Sprintf("runs %s past the end", minutes(c.LastCueMS-v.DurationMS)))
		case ratio < 0.85:
			why = append(why, fmt.Sprintf("ends at %.0f%% of the video", ratio*100))
		default:
			why = append(why, "length fits")
		}
	}

	popular := unknown
	if maxDownloads > 0 {
		popular = math.Log1p(float64(c.Downloads)) / math.Log1p(float64(maxDownloads))
	}

	s := wRelease*release + wFPS*fps + wDuration*duration + wPopular*popular
	// Without a hash match a candidate stays below one that has it.
	s = min(s, 0.99)
	return Ranked{Candidate: c, Score: round(s), Reason: strings.Join(why, ", ")}
}

// durationFit is 1 when the last cue ends in the last 15% of the video (or
// up to 30 s past it), falling to 0 for subtitles that stop at 60% (a
// partial or forced track) or run more than 3 minutes past the end (another
// cut or frame rate).
func durationFit(lastMS, durMS int64) float64 {
	last, dur := float64(lastMS), float64(durMS)
	switch over := last - dur; {
	case over > 180_000:
		return 0
	case over > 30_000:
		return 1 - (over-30_000)/150_000
	}
	ratio := last / dur
	switch {
	case ratio >= 0.85:
		return 1
	case ratio <= 0.6:
		return 0
	}
	return (ratio - 0.6) / 0.25
}

// ReleaseSimilarity compares two release names, 0 to 1: shared words
// (title, year, source, resolution, codec), with the release group worth
// as much as all the others, since one group's subtitles fit its own cut.
func ReleaseSimilarity(a, b string) float64 {
	ta, ga := tokens(a)
	tb, gb := tokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	common := 0
	for w := range ta {
		if tb[w] {
			common++
		}
	}
	words := 2 * float64(common) / float64(len(ta)+len(tb))
	if ga == "" || gb == "" {
		return round(words)
	}
	group := 0.0
	if ga == gb {
		group = 1
	}
	return round(0.5*words + 0.5*group)
}

// tokens splits a release name into lower-case words and its group (the
// part after the last "-", when it is one word).
func tokens(s string) (map[string]bool, string) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, ext := range []string{".srt", ".ass", ".ssa", ".sub", ".vtt", ".mkv", ".mp4", ".avi"} {
		s = strings.TrimSuffix(s, ext)
	}
	group := ""
	if i := strings.LastIndexByte(s, '-'); i >= 0 && !strings.ContainsAny(s[i+1:], " ._") && i+1 < len(s) {
		group = s[i+1:]
	}
	set := map[string]bool{}
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		set[w] = true
	}
	return set, group
}

func minutes(ms int64) string {
	return fmt.Sprintf("%.0f min", float64(ms)/60_000)
}

func round(f float64) float64 {
	return math.Round(f*1000) / 1000
}
