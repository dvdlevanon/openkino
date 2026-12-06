package wikidata

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dvdlevanon/openkino/internal/provider"
)

// TriviaBatch is how many titles one search and one entity request ask
// about: the most Wikidata's API gives at once.
const TriviaBatch = 50

// Facts that are items, by property: awards and nominations (all of them,
// with their year), and the rest by their best rank.
var (
	listProps = map[string]string{"P166": provider.FactAward, "P1411": provider.FactNominated}
	bestProps = map[string]string{"P144": provider.FactBasedOn, "P915": provider.FactFilmedIn, "P840": provider.FactSetIn,
		"P155": provider.FactFollows, "P156": provider.FactFollowedBy}
	moneyProps = map[string]string{"P2130": provider.FactBudget, "P2142": provider.FactBoxOffice}
)

// imdbTitle and wikiLang keep what goes into a request to what it can be.
var (
	imdbTitle = regexp.MustCompile(`^tt\d+$`)
	wikiLang  = regexp.MustCompile(`^[a-z]{2,3}(-[a-z]+)?$`)
)

// TriviaSearch is the search that finds the items with these IMDb ids.
func TriviaSearch(imdbIDs []string) string {
	parts := make([]string, len(imdbIDs))
	for i, id := range imdbIDs {
		parts[i] = "P345=" + id
	}
	return "haswbstatement:" + strings.Join(parts, "|")
}

// Trivia implements provider.TriviaProvider through Wikidata's API (not
// its query service, which gives each client a minute of work a minute):
// the titles' items found by IMDb id, TriviaBatch at a time, their facts
// named in each language (else in any, mul, else English), and their
// Wikipedia article in that language. A busy service is asked again,
// after the wait it asks for.
func (c *Client) Trivia(ctx context.Context, imdbIDs, languages []string) (map[string]map[string]provider.Trivia, error) {
	var langs []string
	for _, l := range languages {
		if wikiLang.MatchString(l) && !slices.Contains(langs, l) {
			langs = append(langs, l)
		}
	}
	if len(langs) == 0 {
		return nil, fmt.Errorf("wikidata: trivia in %q: %w", languages, provider.ErrNotFound)
	}
	var ids []string
	for _, id := range imdbIDs {
		if imdbTitle.MatchString(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	out := map[string]map[string]provider.Trivia{}
	for batch := range slices.Chunk(ids, TriviaBatch) {
		films, err := retry(ctx, c, func() (map[string]*entity, error) { return c.films(ctx, batch, langs) })
		if err != nil {
			return nil, err
		}
		var refs, units []string // the items the facts name; the money's currencies
		for _, f := range films {
			refs = append(refs, f.refs()...)
			units = append(units, f.units()...)
		}
		names, err := c.entities(ctx, refs, "labels", langs)
		if err != nil {
			return nil, err
		}
		if err := c.currencies(ctx, units); err != nil {
			return nil, err
		}
		for _, imdb := range batch {
			f := films[imdb]
			if f == nil {
				continue
			}
			got, err := c.triviaOf(ctx, f, names, langs)
			if err != nil {
				return nil, err
			}
			if len(got) > 0 {
				out[imdb] = got
			}
		}
	}
	return out, nil
}

// films finds the items with these IMDb ids and reads their claims and
// their articles in langs: IMDb id → item. Ids Wikidata does not know are
// left out.
func (c *Client) films(ctx context.Context, ids, langs []string) (map[string]*entity, error) {
	q := url.Values{"action": {"query"}, "list": {"search"}, "srsearch": {TriviaSearch(ids)}, "srlimit": {fmt.Sprint(TriviaBatch)},
		"srprop": {""}, "format": {"json"}, "formatversion": {"2"}}
	var found struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
	}
	err := c.get(ctx, c.api+"/w/api.php?"+q.Encode(), "application/json", &found)
	if errors.Is(err, provider.ErrNotFound) {
		return map[string]*entity{}, nil // none known
	}
	if err != nil {
		return nil, fmt.Errorf("wikidata: search for %d titles: %w", len(ids), err)
	}
	var items []string
	for _, s := range found.Query.Search {
		items = append(items, s.Title)
	}
	sites := make([]string, len(langs))
	for i, l := range langs {
		sites[i] = l + "wiki"
	}
	ents, err := c.entityBatch(ctx, items, "claims|sitelinks/urls", nil, sites)
	if err != nil {
		return nil, err
	}
	out := map[string]*entity{}
	for _, e := range ents {
		for _, s := range e.Claims["P345"] {
			if id := s.Mainsnak.text(); slices.Contains(ids, id) {
				out[id] = e
			}
		}
	}
	return out, nil
}

// entities reads these items (each once, TriviaBatch at a time), with
// props and labels in langs (and mul, en): id → item.
func (c *Client) entities(ctx context.Context, ids []string, props string, langs []string) (map[string]*entity, error) {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	var labels []string
	if strings.Contains(props, "labels") {
		labels = slices.Clone(langs)
		for _, l := range []string{"mul", "en"} {
			if !slices.Contains(labels, l) {
				labels = append(labels, l)
			}
		}
	}
	out := map[string]*entity{}
	for part := range slices.Chunk(ids, TriviaBatch) {
		got, err := retry(ctx, c, func() (map[string]*entity, error) { return c.entityBatch(ctx, part, props, labels, nil) })
		if err != nil {
			return nil, err
		}
		for id, e := range got {
			out[id] = e
		}
	}
	return out, nil
}

// entityBatch is one wbgetentities request.
func (c *Client) entityBatch(ctx context.Context, ids []string, props string, langs, sites []string) (map[string]*entity, error) {
	if len(ids) == 0 {
		return map[string]*entity{}, nil
	}
	q := url.Values{"action": {"wbgetentities"}, "ids": {strings.Join(ids, "|")}, "props": {props}, "format": {"json"}, "formatversion": {"2"}}
	if len(langs) > 0 {
		q.Set("languages", strings.Join(langs, "|"))
	}
	if len(sites) > 0 {
		q.Set("sitefilter", strings.Join(sites, "|"))
	}
	var r struct {
		Entities map[string]*entity `json:"entities"`
	}
	err := c.get(ctx, c.api+"/w/api.php?"+q.Encode(), "application/json", &r)
	if errors.Is(err, provider.ErrNotFound) {
		return map[string]*entity{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("wikidata: %d items: %w", len(ids), err)
	}
	out := map[string]*entity{}
	for id, e := range r.Entities {
		if !e.Missing {
			out[id] = e
		}
	}
	return out, nil
}

// triviaOf is a film's trivia in each language it has any in.
func (c *Client) triviaOf(ctx context.Context, f *entity, names map[string]*entity, langs []string) (map[string]provider.Trivia, error) {
	type fact struct {
		provider.Fact
		item string
	}
	var facts []fact
	for prop, kind := range listProps {
		for _, s := range f.Claims[prop] {
			if item := s.Mainsnak.item(); item != "" && s.Rank != "deprecated" {
				when := 0
				if q := s.Qualifiers["P585"]; len(q) > 0 {
					when = q[0].year()
				}
				facts = append(facts, fact{provider.Fact{Kind: kind, Year: when}, item})
			}
		}
	}
	for prop, kind := range bestProps {
		for _, s := range best(f.Claims[prop]) {
			if item := s.Mainsnak.item(); item != "" {
				facts = append(facts, fact{provider.Fact{Kind: kind}, item})
			}
		}
	}
	// The largest budget and box office, in dollars when there are some.
	var money []provider.Fact
	for _, prop := range []string{"P2130", "P2142"} {
		var pick *provider.Fact
		for _, s := range f.Claims[prop] {
			n, unit := s.Mainsnak.quantity()
			if n <= 0 || s.Rank == "deprecated" {
				continue
			}
			x := provider.Fact{Kind: moneyProps[prop], Amount: n, Currency: c.currency[unit]}
			if pick == nil || x.Currency == pick.Currency && n > pick.Amount || pick.Currency != "USD" && x.Currency == "USD" {
				pick = &x
			}
		}
		if pick != nil {
			money = append(money, *pick)
		}
	}
	order := []string{provider.FactAward, provider.FactNominated, provider.FactBasedOn, provider.FactSetIn, provider.FactFilmedIn,
		provider.FactFollows, provider.FactFollowedBy, provider.FactBudget, provider.FactBoxOffice}
	out := map[string]provider.Trivia{}
	for _, lang := range langs {
		t := provider.Trivia{Source: Name}
		seen := map[provider.Fact]bool{}
		for _, x := range facts {
			n := names[x.item]
			if n == nil {
				continue
			}
			name := cmp.Or(n.label(lang), n.label("mul"), n.label("en"))
			if name == "" {
				continue // no name in any language asked
			}
			v := x.Fact
			v.Value = name
			if !seen[v] {
				seen[v] = true
				t.Facts = append(t.Facts, v)
			}
		}
		t.Facts = append(t.Facts, money...)
		slices.SortStableFunc(t.Facts, func(a, b provider.Fact) int {
			return cmp.Or(cmp.Compare(slices.Index(order, a.Kind), slices.Index(order, b.Kind)), cmp.Compare(b.Year, a.Year), strings.Compare(a.Value, b.Value))
		})
		if link := f.Sitelinks[lang+"wiki"].URL; link != "" {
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
	return out, nil
}

// entity is a Wikidata item as wbgetentities gives it.
type entity struct {
	Missing   bool                   `json:"missing"`
	Claims    map[string][]statement `json:"claims"`
	Sitelinks map[string]struct {
		URL string `json:"url"`
	} `json:"sitelinks"`
	Labels map[string]struct {
		Value string `json:"value"`
	} `json:"labels"`
}

func (e *entity) label(lang string) string { return e.Labels[lang].Value }

// refs are the items a film's facts name.
func (e *entity) refs() []string {
	var out []string
	for prop := range listProps {
		for _, s := range e.Claims[prop] {
			out = append(out, s.Mainsnak.item())
		}
	}
	for prop := range bestProps {
		for _, s := range best(e.Claims[prop]) {
			out = append(out, s.Mainsnak.item())
		}
	}
	return slices.DeleteFunc(out, func(s string) bool { return s == "" })
}

// units are the currencies of a film's budget and box office.
func (e *entity) units() []string {
	var out []string
	for prop := range moneyProps {
		for _, s := range e.Claims[prop] {
			if _, unit := s.Mainsnak.quantity(); unit != "" {
				out = append(out, unit)
			}
		}
	}
	return out
}

// currencies learns the ISO 4217 codes (P498) of the currency items it
// has not met yet; one it cannot learn is "".
func (c *Client) currencies(ctx context.Context, units []string) error {
	var unknown []string
	for _, u := range units {
		if _, ok := c.currency[u]; !ok {
			unknown = append(unknown, u)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	got, err := c.entities(ctx, unknown, "claims", nil)
	if err != nil {
		return err
	}
	if c.currency == nil {
		c.currency = map[string]string{}
	}
	for _, u := range unknown {
		c.currency[u] = ""
		if e := got[u]; e != nil {
			for _, s := range best(e.Claims["P498"]) {
				if code := s.Mainsnak.text(); code != "" {
					c.currency[u] = code
					break
				}
			}
		}
	}
	return nil
}

type statement struct {
	Rank       string            `json:"rank"`
	Mainsnak   snak              `json:"mainsnak"`
	Qualifiers map[string][]snak `json:"qualifiers"`
}

// best are the statements Wikidata counts as true: the preferred ones,
// else the normal ones.
func best(ss []statement) []statement {
	var preferred, normal []statement
	for _, s := range ss {
		switch s.Rank {
		case "preferred":
			preferred = append(preferred, s)
		case "normal":
			normal = append(normal, s)
		}
	}
	if len(preferred) > 0 {
		return preferred
	}
	return normal
}

type snak struct {
	Datavalue struct {
		Type  string          `json:"type"`
		Value json.RawMessage `json:"value"`
	} `json:"datavalue"`
}

// item is the item a snak names, "" when it names none.
func (s snak) item() string {
	if s.Datavalue.Type != "wikibase-entityid" {
		return ""
	}
	var v struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(s.Datavalue.Value, &v)
	return v.ID
}

// text is a snak's string value.
func (s snak) text() string {
	var v string
	if s.Datavalue.Type == "string" {
		_ = json.Unmarshal(s.Datavalue.Value, &v)
	}
	return v
}

// year is a time snak's year, 0 when there is none.
func (s snak) year() int {
	var v struct {
		Time string `json:"time"`
	}
	if s.Datavalue.Type != "time" || json.Unmarshal(s.Datavalue.Value, &v) != nil {
		return 0
	}
	return year(strings.TrimPrefix(v.Time, "+"))
}

// quantity is a quantity snak's amount and its unit's item ("" for none).
func (s snak) quantity() (float64, string) {
	var v struct {
		Amount string `json:"amount"`
		Unit   string `json:"unit"`
	}
	if s.Datavalue.Type != "quantity" || json.Unmarshal(s.Datavalue.Value, &v) != nil {
		return 0, ""
	}
	n, err := strconv.ParseFloat(strings.TrimPrefix(v.Amount, "+"), 64)
	if err != nil {
		return 0, ""
	}
	unit, _ := strings.CutPrefix(v.Unit, "http://www.wikidata.org/entity/")
	if unit == v.Unit {
		unit = "" // "1": no unit
	}
	return n, unit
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
