// Package match is the Matcher brain: it picks which of a metadata
// provider's candidates a parsed file name is, with a confidence and a
// reason. When two candidates fit about equally (a remake, a title shared
// by several films, no year to tell them apart) the confidence is low, so
// identify asks a person instead of guessing.
//
// Rules is the first implementation, behind the Matcher interface.
package match

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

// AutoAccept is the confidence from which a match needs no question.
const AutoAccept = 0.75

// Query is what the name says.
type Query struct {
	Title string
	Year  int    // 0 if unknown
	Kind  string // meta.KindMovie, meta.KindSeries or "" if unknown
	// An episode's name may say more, for Confirm.
	Season, Episode int
	EpisodeTitle    string
	Of              int // "1of6": the series has 6 episodes; 0 if not said
}

// Facts are what a provider says about a candidate series at the name's
// season and episode, for Confirm.
type Facts struct {
	// Known is false when the provider could not say (then the candidate
	// is neither confirmed nor ruled out).
	Known bool
	// HasEpisode is whether the series has that episode at all.
	HasEpisode bool
	// EpisodeTitles are the episode's titles, in any language.
	EpisodeTitles []string
	// SeasonEpisodes is how many episodes the season has; 0 if unknown.
	SeasonEpisodes int
}

// Scored is a candidate with its score.
type Scored struct {
	Candidate provider.Candidate
	Score     float64
	Why       string
}

// Decision is the Matcher's answer.
type Decision struct {
	// Best is the chosen candidate, nil if there were none.
	Best       *provider.Candidate
	Confidence float64
	Reason     string
	// Ranked holds every candidate, best first, for a person to choose from.
	Ranked []Scored
}

// Matcher is the Matcher brain.
type Matcher interface {
	Match(q Query, candidates []provider.Candidate) Decision
	// Confirm judges an unclear series match again with what the name says
	// about its episode, given facts about the ranked candidates (by their
	// index in d.Ranked; a candidate without facts was not looked at).
	Confirm(q Query, d Decision, facts map[int]Facts) Decision
}

// Rules matches by title similarity (to the title or the original title,
// ignoring case, accents, punctuation and leading articles), year
// (one year off is common across release dates), and kind. Popularity
// only breaks ties in the ranking; it never makes a match more certain.
type Rules struct{}

var _ Matcher = Rules{}

// Thresholds.
const (
	// close: a runner-up within this of the best makes the match ambiguous.
	closeScore = 0.1
	// ambiguous caps the confidence of an ambiguous match.
	ambiguous = 0.5
)

// Match implements Matcher.
func (Rules) Match(q Query, candidates []provider.Candidate) Decision {
	if len(candidates) == 0 {
		return Decision{Reason: "no candidates to choose from"}
	}
	ranked := make([]Scored, len(candidates))
	for i, c := range candidates {
		ranked[i] = score(q, c)
	}
	slices.SortStableFunc(ranked, func(a, b Scored) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(b.Candidate.Popularity, a.Candidate.Popularity))
	})
	best := ranked[0]
	d := Decision{Best: &ranked[0].Candidate, Confidence: best.Score, Reason: best.Why, Ranked: ranked}
	// Close runners-up make it ambiguous, unless only the best has both
	// the title and the year exactly.
	exact := best.Score >= 0.999 && len(ranked) > 1 && ranked[1].Score < 0.999
	if len(ranked) > 1 && ranked[1].Score >= best.Score-closeScore && best.Score > 0 && !exact {
		second := ranked[1]
		why := "the year does not tell them apart"
		if q.Year == 0 {
			why = "there is no year to tell them apart"
		}
		d.Confidence = min(best.Score, ambiguous)
		d.Reason = fmt.Sprintf("%s and %s fit about equally; %s", label(best.Candidate), label(second.Candidate), why)
	}
	return d
}

// Thresholds for Confirm.
const (
	// confirmTitle: the least title similarity for an episode's title to
	// confirm a candidate; confirmCount: for the "of N" count alone, which
	// many series share.
	confirmTitle = 0.6
	confirmCount = 0.8
	// confirmed is the confidence of a candidate only it confirmed.
	confirmed = 0.9
)

// genericEpisode are episode titles too common to tell series apart.
var genericEpisode = regexp.MustCompile(`^(?:pilot|finale|episode \d+|part \d+|chapter \d+|\d+)$`)

// ConfirmCandidates reports which candidates Confirm would look at, by
// their index in d.Ranked: series whose title is close enough, at most
// limit, best first. None when the name says nothing about its episode.
func ConfirmCandidates(q Query, d Decision, limit int) []int {
	if q.Episode < 1 || (episodeTitle(q.EpisodeTitle) == "" && q.Of == 0) {
		return nil
	}
	var out []int
	for i, r := range d.Ranked {
		if len(out) == limit {
			break
		}
		if r.Candidate.Kind == meta.KindSeries && titleSimilarity(q, r.Candidate) >= confirmTitle {
			out = append(out, i)
		}
	}
	return out
}

// episodeTitle is a name's episode title worth comparing, "" if it is too
// short ("The", a cut-off name) or too common ("Pilot", "Part 2"). "The
// Key" is a title.
func episodeTitle(t string) string {
	n := normalize(t)
	if n == "" || len([]rune(n)) < 4 && len(strings.Fields(t)) < 2 || genericEpisode.MatchString(n) {
		return ""
	}
	return n
}

// Confirm implements Matcher. A candidate is confirmed when its episode
// has the name's episode title, or else when its season has as many
// episodes as the name's "1of6" says and its title is close; the episode
// title counts first (many series have three episodes). A candidate
// without that episode is ruled out. When exactly one candidate is
// confirmed, it is the match.
func (Rules) Confirm(q Query, d Decision, facts map[int]Facts) Decision {
	et := episodeTitle(q.EpisodeTitle)
	var byTitle, byCount []int
	whys := map[int]string{}
	for i, f := range facts {
		if i < 0 || i >= len(d.Ranked) || !f.Known || !f.HasEpisode {
			continue
		}
		c := d.Ranked[i].Candidate
		sim := titleSimilarity(q, c)
		if c.Kind != meta.KindSeries || sim < confirmTitle {
			continue
		}
		switch {
		case et != "" && slices.ContainsFunc(f.EpisodeTitles, func(t string) bool { return similarity(et, t) >= 0.8 }):
			byTitle = append(byTitle, i)
			whys[i] = fmt.Sprintf("its S%02dE%02d is %q, as the name says", q.Season, q.Episode, q.EpisodeTitle)
		case q.Of > 0 && f.SeasonEpisodes == q.Of && sim >= confirmCount:
			byCount = append(byCount, i)
			whys[i] = fmt.Sprintf("its season %d has %d episodes, as the name's \"%d of %d\" says", q.Season, q.Of, q.Episode, q.Of)
		}
	}
	hits := byTitle
	if len(hits) == 0 {
		hits = byCount
	}
	if len(hits) != 1 {
		return d
	}
	best := d.Ranked[hits[0]]
	return Decision{Best: &d.Ranked[hits[0]].Candidate, Confidence: max(best.Score, confirmed),
		Reason: best.Why + ", and " + whys[hits[0]], Ranked: d.Ranked}
}

func titleSimilarity(q Query, c provider.Candidate) float64 {
	return max(similarity(q.Title, c.Title), similarity(q.Title, c.OriginalTitle))
}

func score(q Query, c provider.Candidate) Scored {
	sim := titleSimilarity(q, c)
	var s float64
	var why []string
	switch {
	case sim >= 0.999:
		why = append(why, "the title matches")
	case sim >= 0.8:
		why = append(why, "the title is close")
	default:
		why = append(why, fmt.Sprintf("the title is different (%.2f alike)", sim))
	}
	switch diff := abs(q.Year - c.Year); {
	case q.Year == 0:
		// Without a year a match is never certain.
		s = 0.8 * sim
		why = append(why, "no year to check")
	case c.Year == 0:
		s = 0.75 * sim
		why = append(why, "the candidate has no year")
	case diff == 0:
		s = sim
		if sim >= 0.8 {
			why = append(why, "so does the year")
		} else {
			why = append(why, "the year matches")
		}
	case diff == 1:
		s = sim * (0.55 + 0.45*0.75)
		why = append(why, fmt.Sprintf("the year is one off (%d, not %d)", c.Year, q.Year))
	case diff == 2:
		s = sim * (0.55 + 0.45*0.3)
		why = append(why, fmt.Sprintf("the year is two off (%d, not %d)", c.Year, q.Year))
	default:
		s = sim * 0.55
		why = append(why, fmt.Sprintf("the year is %d, not %d", c.Year, q.Year))
	}
	if q.Kind != "" && c.Kind != "" && q.Kind != c.Kind {
		s *= 0.5
		why = append(why, "but it is a "+c.Kind)
	}
	return Scored{Candidate: c, Score: round(s), Why: label(c) + ": " + strings.Join(why, ", ")}
}

func label(c provider.Candidate) string {
	if c.Year == 0 {
		return c.Title
	}
	return fmt.Sprintf("%s (%d)", c.Title, c.Year)
}

// similarity of two titles, 0 to 1: the better of word overlap (Dice) and
// character edit distance, after normalising both.
func similarity(a, b string) float64 {
	na, nb := normalize(a), normalize(b)
	if na == "" || nb == "" {
		return 0
	}
	if na == nb {
		return 1
	}
	wa, wb := strings.Fields(na), strings.Fields(nb)
	common := 0
	used := make([]bool, len(wb))
	for _, w := range wa {
		for j, x := range wb {
			if !used[j] && w == x {
				used[j] = true
				common++
				break
			}
		}
	}
	dice := 2 * float64(common) / float64(len(wa)+len(wb))
	ra, rb := []rune(na), []rune(nb)
	edit := 1 - float64(levenshtein(ra, rb))/float64(max(len(ra), len(rb)))
	return round(max(dice, edit))
}

var stripMarks = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// normalize lower-cases, drops accents and punctuation, spells "&" as
// "and", and drops a leading article.
func normalize(s string) string {
	if t, _, err := transform.String(stripMarks, s); err == nil {
		s = t
	}
	s = strings.ToLower(strings.ReplaceAll(s, "&", " and "))
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '\'' || r == '’' || r == '׳':
			// "Ocean's" and "Oceans" are the same word; so are "צ'רלי"
			// and "צ׳רלי" (a Hebrew geresh).
		default:
			b.WriteByte(' ')
		}
	}
	words := strings.Fields(b.String())
	if len(words) > 1 {
		switch words[0] {
		case "the", "a", "an":
			words = words[1:]
		}
	}
	return strings.Join(words, " ")
}

func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func round(f float64) float64 {
	return float64(int(f*1000+0.5)) / 1000
}
