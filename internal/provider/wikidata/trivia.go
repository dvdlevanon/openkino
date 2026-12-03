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
	"time"

	"github.com/dvdlevanon/openkino/internal/provider"
)

// factsWhere picks a film's facts, each binding naming its ?kind: awards
// won and nominations (with their year), what it adapts, where it was
// filmed and is set, the films before and after it, its budget and box
// office (amount and currency), and its article in the language.
const factsWhere = `{ ?f p:P166 ?s. ?s ps:P166 ?v. OPTIONAL { ?s pq:P585 ?when } BIND("award" AS ?kind) }` +
	` UNION { ?f p:P1411 ?s. ?s ps:P1411 ?v. OPTIONAL { ?s pq:P585 ?when } BIND("nominated" AS ?kind) }` +
	` UNION { ?f wdt:P144 ?v. BIND("based-on" AS ?kind) }` +
	` UNION { ?f wdt:P915 ?v. BIND("filmed-in" AS ?kind) }` +
	` UNION { ?f wdt:P840 ?v. BIND("set-in" AS ?kind) }` +
	` UNION { ?f wdt:P155 ?v. BIND("follows" AS ?kind) }` +
	` UNION { ?f wdt:P156 ?v. BIND("followed-by" AS ?kind) }` +
	` UNION { ?f p:P2130 ?s. ?s psv:P2130 ?q. ?q wikibase:quantityAmount ?amount; wikibase:quantityUnit ?u. OPTIONAL { ?u wdt:P498 ?cur } BIND("budget" AS ?kind) }` +
	` UNION { ?f p:P2142 ?s. ?s psv:P2142 ?q. ?q wikibase:quantityAmount ?amount; wikibase:quantityUnit ?u. OPTIONAL { ?u wdt:P498 ?cur } BIND("box-office" AS ?kind) }`

// TriviaQuery is the SPARQL query for a title's facts in language, its
// names in that language, else in any (mul), else in English.
func TriviaQuery(imdbID, language string) string {
	return `SELECT ?kind ?v ?vLabel ?when ?amount ?cur ?article WHERE { ?f wdt:P345 "` + imdbID + `". { ` + factsWhere +
		` } UNION { ?article schema:about ?f; schema:isPartOf <https://` + language + `.wikipedia.org/>. BIND("article" AS ?kind) }` +
		` SERVICE wikibase:label { bd:serviceParam wikibase:language "` + language + `,mul,en". } }`
}

// imdbTitle and wikiLang keep what goes into a query to what it can be.
var (
	imdbTitle = regexp.MustCompile(`^tt\d+$`)
	wikiLang  = regexp.MustCompile(`^[a-z]{2,3}(-[a-z]+)?$`)
	qid       = regexp.MustCompile(`^Q\d+$`) // a thing with no name in any language asked
)

// Trivia gives a title's facts from Wikidata and its Wikipedia article in
// language. A title Wikidata does not know, or knows nothing about, is
// ErrNotFound. A busy service is asked again, a little later, twice.
func (c *Client) Trivia(ctx context.Context, imdbID, language string) (provider.Trivia, error) {
	if !imdbTitle.MatchString(imdbID) || !wikiLang.MatchString(language) {
		return provider.Trivia{}, fmt.Errorf("wikidata: trivia for %q in %q: %w", imdbID, language, provider.ErrNotFound)
	}
	t, err := c.trivia(ctx, imdbID, language)
	for try := 1; try < Tries && errors.Is(err, provider.ErrUnavailable); try++ {
		select {
		case <-ctx.Done():
			return provider.Trivia{}, ctx.Err()
		case <-time.After(c.pause * time.Duration(try)):
		}
		t, err = c.trivia(ctx, imdbID, language)
	}
	return t, err
}

func (c *Client) trivia(ctx context.Context, imdbID, language string) (provider.Trivia, error) {
	var r results
	if err := c.get(ctx, c.base+"/sparql?"+url.Values{"query": {TriviaQuery(imdbID, language)}}.Encode(), "application/sparql-results+json", &r); err != nil {
		return provider.Trivia{}, fmt.Errorf("wikidata: trivia for %s: %w", imdbID, err)
	}
	t := provider.Trivia{Source: Name}
	var article string
	seen := map[string]bool{}
	money := map[string]provider.Fact{} // the largest budget and box office
	for _, b := range r.Results.Bindings {
		kind := b["kind"].Value
		switch kind {
		case "article":
			article = b["article"].Value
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
			name := b["vLabel"].Value
			if name == "" || qid.MatchString(name) {
				continue
			}
			f := provider.Fact{Kind: kind, Value: name, Year: year(b["when"].Value)}
			if key := fmt.Sprint(f.Kind, "\x00", f.Value, "\x00", f.Year); !seen[key] {
				seen[key] = true
				t.Facts = append(t.Facts, f)
			}
		}
	}
	for _, kind := range []string{provider.FactBudget, provider.FactBoxOffice} {
		if f, ok := money[kind]; ok {
			t.Facts = append(t.Facts, f)
		}
	}
	// Facts by kind in a fixed order; awards newest first, then by name.
	order := []string{provider.FactAward, provider.FactNominated, provider.FactBasedOn, provider.FactSetIn, provider.FactFilmedIn,
		provider.FactFollows, provider.FactFollowedBy, provider.FactBudget, provider.FactBoxOffice}
	slices.SortStableFunc(t.Facts, func(a, b provider.Fact) int {
		return cmp.Or(cmp.Compare(slices.Index(order, a.Kind), slices.Index(order, b.Kind)), cmp.Compare(b.Year, a.Year), strings.Compare(a.Value, b.Value))
	})
	if article != "" {
		a, err := c.article(ctx, language, article)
		if err != nil && !errors.Is(err, provider.ErrNotFound) {
			return provider.Trivia{}, err
		}
		t.Article = a
	}
	if len(t.Facts) == 0 && t.Article == nil {
		return provider.Trivia{}, fmt.Errorf("wikidata: nothing known about %s in %s: %w", imdbID, language, provider.ErrNotFound)
	}
	return t, nil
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
