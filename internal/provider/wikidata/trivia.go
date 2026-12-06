package wikidata

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dvdlevanon/openkino/internal/provider"
)

// factsWhere picks a film's facts that are items (?v), each binding naming
// its ?kind: awards won and nominations (with their year), what it adapts,
// where it was filmed and is set, and the films before and after it.
const factsWhere = `{ ?f p:P166 ?s. ?s ps:P166 ?v. OPTIONAL { ?s pq:P585 ?when } BIND("award" AS ?kind) }` +
	` UNION { ?f p:P1411 ?s. ?s ps:P1411 ?v. OPTIONAL { ?s pq:P585 ?when } BIND("nominated" AS ?kind) }` +
	` UNION { ?f wdt:P144 ?v. BIND("based-on" AS ?kind) }` +
	` UNION { ?f wdt:P915 ?v. BIND("filmed-in" AS ?kind) }` +
	` UNION { ?f wdt:P840 ?v. BIND("set-in" AS ?kind) }` +
	` UNION { ?f wdt:P155 ?v. BIND("follows" AS ?kind) }` +
	` UNION { ?f wdt:P156 ?v. BIND("followed-by" AS ?kind) }`

// moneyWhere picks a film's budget and box office (amount and currency):
// facts without an item, kept apart from those whose names are looked up.
const moneyWhere = `{ ?f p:P2130 ?s. ?s psv:P2130 ?q. ?q wikibase:quantityAmount ?amount; wikibase:quantityUnit ?u. OPTIONAL { ?u wdt:P498 ?cur } BIND("budget" AS ?kind) }` +
	` UNION { ?f p:P2142 ?s. ?s psv:P2142 ?q. ?q wikibase:quantityAmount ?amount; wikibase:quantityUnit ?u. OPTIONAL { ?u wdt:P498 ?cur } BIND("box-office" AS ?kind) }`

// TriviaQuery is the SPARQL query for a title's facts with their names
// in each language (and in any, mul, and English to fall back on), and its
// Wikipedia articles in those languages. One query serves every language:
// the facts are the same, only their names and the article differ. Names
// are read as labels, not through Wikidata's label service, which is slow.
func TriviaQuery(imdbID string, languages []string) string {
	langs := slices.Clone(languages)
	for _, l := range []string{"mul", "en"} {
		if !slices.Contains(langs, l) {
			langs = append(langs, l)
		}
	}
	quoted := make([]string, len(langs))
	for i, l := range langs {
		quoted[i] = `"` + l + `"`
	}
	wikis := make([]string, len(languages))
	for i, l := range languages {
		wikis[i] = "<https://" + l + ".wikipedia.org/>"
	}
	return `SELECT ?kind ?v ?l ?when ?amount ?cur ?article WHERE { ?f wdt:P345 "` + imdbID + `". { { ` + factsWhere +
		` } OPTIONAL { ?v rdfs:label ?l. FILTER(LANG(?l) IN (` + strings.Join(quoted, ", ") + `)) } }` +
		` UNION ` + moneyWhere +
		` UNION { VALUES ?wiki { ` + strings.Join(wikis, " ") + ` } ?article schema:about ?f; schema:isPartOf ?wiki. BIND("article" AS ?kind) } }`
}

// imdbTitle and wikiLang keep what goes into a query to what it can be.
var (
	imdbTitle = regexp.MustCompile(`^tt\d+$`)
	wikiLang  = regexp.MustCompile(`^[a-z]{2,3}(-[a-z]+)?$`)
)

// Trivia gives a title's facts from Wikidata and its Wikipedia article in
// each language, by language; a language with nothing is left out. A
// title Wikidata does not know, or knows nothing about, is ErrNotFound. A
// busy service is asked again, after the wait it asks for.
func (c *Client) Trivia(ctx context.Context, imdbID string, languages []string) (map[string]provider.Trivia, error) {
	var langs []string
	for _, l := range languages {
		if wikiLang.MatchString(l) && !slices.Contains(langs, l) {
			langs = append(langs, l)
		}
	}
	if !imdbTitle.MatchString(imdbID) || len(langs) == 0 {
		return nil, fmt.Errorf("wikidata: trivia for %q in %q: %w", imdbID, languages, provider.ErrNotFound)
	}
	return retry(ctx, c, func() (map[string]provider.Trivia, error) { return c.trivia(ctx, imdbID, langs) })
}

// fact is one fact as the query gives it, with its names by language.
type fact struct {
	provider.Fact
	names map[string]string
}

func (c *Client) trivia(ctx context.Context, imdbID string, langs []string) (map[string]provider.Trivia, error) {
	var r results
	if err := c.get(ctx, c.base+"/sparql?"+url.Values{"query": {TriviaQuery(imdbID, langs)}}.Encode(), "application/sparql-results+json", &r); err != nil {
		return nil, fmt.Errorf("wikidata: trivia for %s: %w", imdbID, err)
	}
	articles := map[string]string{} // by language
	var facts []*fact
	byKey := map[string]*fact{}
	money := map[string]provider.Fact{} // the largest budget and box office
	for _, b := range r.Results.Bindings {
		kind := b["kind"].Value
		switch kind {
		case "article":
			if u, err := url.Parse(b["article"].Value); err == nil {
				if l, ok := strings.CutSuffix(u.Host, ".wikipedia.org"); ok {
					articles[l] = b["article"].Value
				}
			}
		case provider.FactBudget, provider.FactBoxOffice:
			n, err := strconv.ParseFloat(strings.TrimPrefix(b["amount"].Value, "+"), 64)
			if err != nil || n <= 0 {
				continue
			}
			f := provider.Fact{Kind: kind, Amount: n, Currency: b["cur"].Value}
			if old, ok := money[kind]; !ok || f.Currency == old.Currency && n > old.Amount || old.Currency != "USD" && f.Currency == "USD" {
				money[kind] = f
			}
		default:
			when := year(b["when"].Value)
			key := fmt.Sprint(kind, "\x00", b["v"].Value, "\x00", when)
			f := byKey[key]
			if f == nil {
				f = &fact{Fact: provider.Fact{Kind: kind, Year: when}, names: map[string]string{}}
				byKey[key] = f
				facts = append(facts, f)
			}
			if l := b["l"]; l.Value != "" {
				f.names[l.Lang] = l.Value
			}
		}
	}
	// Facts by kind in a fixed order; awards newest first, then by name.
	order := []string{provider.FactAward, provider.FactNominated, provider.FactBasedOn, provider.FactSetIn, provider.FactFilmedIn,
		provider.FactFollows, provider.FactFollowedBy, provider.FactBudget, provider.FactBoxOffice}
	out := map[string]provider.Trivia{}
	for _, lang := range langs {
		t := provider.Trivia{Source: Name}
		seen := map[string]bool{}
		for _, f := range facts {
			name := cmp.Or(f.names[lang], f.names["mul"], f.names["en"])
			if name == "" {
				continue // no name in any language asked
			}
			x := f.Fact
			x.Value = name
			if key := fmt.Sprint(x.Kind, "\x00", x.Value, "\x00", x.Year); !seen[key] {
				seen[key] = true
				t.Facts = append(t.Facts, x)
			}
		}
		for _, kind := range []string{provider.FactBudget, provider.FactBoxOffice} {
			if f, ok := money[kind]; ok {
				t.Facts = append(t.Facts, f)
			}
		}
		slices.SortStableFunc(t.Facts, func(a, b provider.Fact) int {
			return cmp.Or(cmp.Compare(slices.Index(order, a.Kind), slices.Index(order, b.Kind)), cmp.Compare(b.Year, a.Year), strings.Compare(a.Value, b.Value))
		})
		if link := articles[lang]; link != "" {
			a, err := retry(ctx, c, func() (*provider.Article, error) { return c.article(ctx, lang, link) })
			if err != nil && !errors.Is(err, provider.ErrNotFound) {
				return nil, err
			}
			t.Article = a
		}
		if len(t.Facts) > 0 || t.Article != nil {
			out[lang] = t
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("wikidata: nothing known about %s: %w", imdbID, provider.ErrNotFound)
	}
	return out, nil
}

// extracts is the answer of Wikipedia's TextExtracts.
type extracts struct {
	Query struct {
		Pages []struct {
			Title   string `json:"title"`
			Missing bool   `json:"missing"`
			Extract string `json:"extract"`
		} `json:"pages"`
	} `json:"query"`
}

// article fetches the article at link (a Wikipedia page URL) as plain
// text, from this client's Wikipedia for language.
func (c *Client) article(ctx context.Context, language, link string) (*provider.Article, error) {
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(u.Path, "/wiki/") {
		return nil, fmt.Errorf("wikidata: article %q: %w", link, provider.ErrNotFound)
	}
	page := strings.ReplaceAll(strings.TrimPrefix(u.Path, "/wiki/"), "_", " ")
	q := url.Values{"action": {"query"}, "prop": {"extracts"}, "explaintext": {"1"}, "exsectionformat": {"wiki"},
		"redirects": {"1"}, "format": {"json"}, "formatversion": {"2"}, "titles": {page}}
	var x extracts
	if err := c.get(ctx, strings.ReplaceAll(c.wiki, "{lang}", language)+"/w/api.php?"+q.Encode(), "application/json", &x); err != nil {
		return nil, fmt.Errorf("wikipedia: %s: %w", page, err)
	}
	if len(x.Query.Pages) == 0 || x.Query.Pages[0].Missing || strings.TrimSpace(x.Query.Pages[0].Extract) == "" {
		return nil, fmt.Errorf("wikipedia: %s: %w", page, provider.ErrNotFound)
	}
	p := x.Query.Pages[0]
	a := Split(language, p.Extract)
	a.Title, a.URL = p.Title, link
	return a, nil
}

// skip are, per language, the sections a page about a film leaves out:
// its story (spoilers), its cast and episodes (the page lists them) and
// an article's apparatus. A heading is skipped when it is one of these, or
// starts with one and a space ("Plot summary", "Cast and characters"). In
// a language not here, only the lead is kept.
var skip = map[string][]string{
	"en": {"plot", "synopsis", "premise", "story", "summary", "storyline", "cast", "characters", "main cast", "voice cast",
		"episodes", "series overview", "track listing", "see also", "notes", "references", "bibliography", "further reading",
		"external links", "sources", "citations", "footnotes", "explanatory notes", "gallery", "works cited"},
	"he": {"עלילה", "עלילת הסרט", "עלילת הסדרה", "קווי העלילה", "תקציר", "תקציר העלילה", "שחקנים", "צוות שחקנים", "שחקנים ודמויות",
		"דמויות", "דמויות ושחקנים", "פרקים", "רשימת פרקים", "רשימת רצועות", "ראו גם", "הערות שוליים", "לקריאה נוספת",
		"קישורים חיצוניים", "מקורות", "גלריה", "הערות"},
}

func skipped(language, heading string) bool {
	h := strings.ToLower(strings.TrimSpace(heading))
	for _, s := range skip[language] {
		if h == s || strings.HasPrefix(h, s+" ") {
			return true
		}
	}
	return false
}

// Limits on what an article keeps, in characters: its lead, each section,
// and all of it.
const (
	LeadMax    = 3000
	SectionMax = 5000
	ArticleMax = 40000
)

var heading = regexp.MustCompile(`^(={2,6})\s*(.*?)\s*={2,6}$`)

// Split cuts an article's plain text (headings as "== Heading ==") into
// its lead and the sections language keeps, each within its limit.
func Split(language, text string) *provider.Article {
	a := &provider.Article{}
	var cur *provider.Section
	var body []string
	dropFrom := 0 // while > 0: inside a skipped section of this level
	flush := func() {
		txt := clip(strings.Join(body, "\n"), SectionMax)
		body = nil
		if cur == nil {
			a.Lead = clip(txt, LeadMax)
			return
		}
		cur.Text = txt
		a.Sections = append(a.Sections, *cur)
	}
	for line := range strings.SplitSeq(text, "\n") {
		m := heading.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			if dropFrom == 0 {
				body = append(body, line)
			}
			continue
		}
		level := len(m[1])
		if dropFrom > 0 && level > dropFrom {
			continue // a part of a skipped section
		}
		if dropFrom == 0 {
			flush()
		}
		dropFrom = 0
		if _, known := skip[language]; !known || skipped(language, m[2]) {
			dropFrom = level
			cur = nil
			continue
		}
		cur = &provider.Section{Heading: m[2], Level: level}
	}
	if dropFrom == 0 {
		flush()
	}
	// A heading with no text of its own keeps its place only for the
	// subsections under it; empty ones at the end go.
	var out []provider.Section
	total := len(a.Lead)
	for i, s := range a.Sections {
		hasChild := i+1 < len(a.Sections) && a.Sections[i+1].Level > s.Level
		if s.Text == "" && !hasChild {
			continue
		}
		if total+len(s.Text) > ArticleMax {
			break
		}
		total += len(s.Text)
		out = append(out, s)
	}
	a.Sections = out
	return a
}

// clip trims text and cuts it, past max, at the end of the last paragraph
// (or else sentence) that fits.
func clip(text string, max int) string {
	text = strings.TrimSpace(multiBlank.ReplaceAllString(text, "\n\n"))
	if len(text) <= max {
		return text
	}
	cut := text[:max]
	if i := strings.LastIndex(cut, "\n"); i > max/2 {
		return strings.TrimSpace(cut[:i])
	}
	if i := strings.LastIndex(cut, ". "); i > max/2 {
		return cut[:i+1]
	}
	return strings.TrimSpace(strings.ToValidUTF8(cut, "")) + "…"
}

var multiBlank = regexp.MustCompile(`\n{3,}`)
