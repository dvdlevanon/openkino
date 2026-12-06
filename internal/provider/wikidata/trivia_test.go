package wikidata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/provider"
)

type obj = map[string]any

// film is a film's item: its IMDb id, claims by property and articles by
// language ("en": "https://en.wikipedia.org/wiki/…").
func film(imdb string, claims map[string][]obj, links map[string]string) obj {
	all := map[string][]obj{"P345": {{"rank": "normal", "mainsnak": obj{"datavalue": obj{"type": "string", "value": imdb}}}}}
	for k, v := range claims {
		all[k] = v
	}
	sites := obj{}
	for l, u := range links {
		sites[l+"wiki"] = obj{"url": u}
	}
	return obj{"claims": all, "sitelinks": sites}
}

// is is a claim naming an item, with a year when one is given.
func is(item string, year ...int) obj {
	s := obj{"rank": "normal", "mainsnak": obj{"datavalue": obj{"type": "wikibase-entityid", "value": obj{"id": item}}}}
	if len(year) > 0 {
		s["qualifiers"] = obj{"P585": []obj{{"datavalue": obj{"type": "time", "value": obj{"time": fmt.Sprintf("+%d-03-27T00:00:00Z", year[0])}}}}}
	}
	return s
}

func ranked(s obj, rank string) obj { s["rank"] = rank; return s }

// amount is a claim of a sum in a currency item.
func amount(n, unit string) obj {
	return obj{"rank": "normal", "mainsnak": obj{"datavalue": obj{"type": "quantity", "value": obj{"amount": n, "unit": "http://www.wikidata.org/entity/" + unit}}}}
}

// named is an item with these labels ("en:Heat").
func named(labels ...string) obj {
	ls := obj{}
	for _, l := range labels {
		lang, v, _ := strings.Cut(l, ":")
		ls[lang] = obj{"value": v}
	}
	return obj{"labels": ls}
}

// usd is the dollar's item, with its ISO code.
var usd = obj{"claims": obj{"P498": []obj{{"rank": "normal", "mainsnak": obj{"datavalue": obj{"type": "string", "value": "USD"}}}}}}

// wiki fakes Wikidata's API (a search by IMDb id, items by id) and each
// language's Wikipedia (one page text per title) under /<lang>. busy says
// how many requests are turned away first. It counts the API requests.
func wiki(t *testing.T, items map[string]obj, pages map[string]string, busy int) (*Client, *int) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != userAgent {
			t.Errorf("user agent: %q", r.Header.Get("User-Agent"))
		}
		if busy > 0 {
			busy--
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		q := r.URL.Query()
		if r.URL.Path == "/w/api.php" {
			calls++
			switch {
			case q.Get("list") == "search":
				var hits []obj
				for id, it := range items {
					claims, _ := it["claims"].(map[string][]obj)
					for _, s := range claims["P345"] {
						if imdb := s["mainsnak"].(obj)["datavalue"].(obj)["value"]; strings.Contains(q.Get("srsearch")+"|", fmt.Sprintf("P345=%s|", imdb)) {
							hits = append(hits, obj{"title": id})
						}
					}
				}
				_ = json.NewEncoder(w).Encode(obj{"query": obj{"search": hits}})
			case q.Get("action") == "wbgetentities":
				ids := strings.Split(q.Get("ids"), "|")
				if len(ids) > TriviaBatch {
					t.Errorf("%d items in one request", len(ids))
				}
				ents := obj{}
				for _, id := range ids {
					if it, ok := items[id]; ok {
						ents[id] = it
					} else {
						ents[id] = obj{"missing": true}
					}
				}
				_ = json.NewEncoder(w).Encode(obj{"entities": ents})
			default:
				t.Errorf("api request: %s", r.URL)
			}
			return
		}
		lang, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/w/api.php")
		if !ok || q.Get("prop") != "extracts" || q.Get("explaintext") != "1" || q.Get("formatversion") != "2" {
			t.Errorf("wikipedia request: %s", r.URL)
		}
		title := q.Get("titles")
		text, found := pages[lang+":"+title]
		page := obj{"title": title, "extract": text}
		if !found {
			page = obj{"title": title, "missing": true}
		}
		_ = json.NewEncoder(w).Encode(obj{"query": obj{"pages": []any{page}}})
	}))
	t.Cleanup(srv.Close)
	return &Client{api: srv.URL, wiki: srv.URL + "/{lang}", http: srv.Client(), log: slog.New(slog.DiscardHandler)}, &calls
}

const godfatherText = `The Godfather is a 1972 American epic gangster film.


It is widely regarded as one of the greatest films of all time.

== Plot ==
Don Vito Corleone is the head of the family.
=== The wedding ===
Spoilers.

== Cast ==
Marlon Brando as Vito Corleone

== Production ==

=== Development ===
Paramount bought the rights before the novel was published.

=== Casting ===
Coppola wanted Brando.

== Reception ==
It was the highest-grossing film of 1972.

== See also ==
List of films

== References ==
1. A source.`

func TestTrivia(t *testing.T) {
	items := map[string]obj{
		"Q47703": film("tt0068646", map[string][]obj{
			"P166": {is("Q102427", 1973), is("Q1", 1973), is("Q2"), ranked(is("Q3", 1990), "deprecated")},
			// Three actors nominated for the same award: one line.
			"P1411": {is("Q4", 1973), is("Q4", 1973), is("Q4", 1973)},
			"P144":  {is("Q5")},
			"P915":  {is("Q99999999")}, // no name in any language asked: left out
			"P156":  {is("Q6")},
			"P840":  {ranked(is("Q7"), "preferred"), is("Q8")}, // the preferred one only
			"P2142": {amount("+250000000", "Q4917"), amount("+134966411", "Q4917"), amount("+900000000", "Q1")},
			"P2130": {amount("+6000000", "Q4917")},
		}, map[string]string{"en": "https://en.wikipedia.org/wiki/The_Godfather"}),
		"Q102427":   named("en:Academy Award for Best Picture"),
		"Q1":        named("en:Golden Globe Award for Best Screenplay"),
		"Q2":        named("mul:National Board of Review: Top Ten Films"),
		"Q3":        named("en:Wrong award"),
		"Q4":        named("en:Academy Award for Best Supporting Actor"),
		"Q5":        named("en:The Godfather"),
		"Q6":        named("en:The Godfather Part II"),
		"Q7":        named("en:New York City"),
		"Q8":        named("en:Nevada"),
		"Q99999999": named("fr:Quelque part"),
		"Q4917":     usd,
	}
	c, _ := wiki(t, items, map[string]string{"en:The Godfather": godfatherText}, 0)
	all, err := c.Trivia(context.Background(), []string{"tt0068646"}, []string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	got := all["tt0068646"]["en"]
	want := []provider.Fact{
		{Kind: "award", Value: "Academy Award for Best Picture", Year: 1973},
		{Kind: "award", Value: "Golden Globe Award for Best Screenplay", Year: 1973},
		{Kind: "award", Value: "National Board of Review: Top Ten Films"},
		{Kind: "nominated", Value: "Academy Award for Best Supporting Actor", Year: 1973},
		{Kind: "based-on", Value: "The Godfather"},
		{Kind: "set-in", Value: "New York City"},
		{Kind: "followed-by", Value: "The Godfather Part II"},
		{Kind: "budget", Amount: 6000000, Currency: "USD"},
		{Kind: "box-office", Amount: 250000000, Currency: "USD"},
	}
	if !slices.Equal(got.Facts, want) {
		t.Errorf("facts:\n%+v\nwant\n%+v", got.Facts, want)
	}
	a := got.Article
	if a == nil || a.Title != "The Godfather" || a.URL != "https://en.wikipedia.org/wiki/The_Godfather" {
		t.Fatalf("article: %+v", a)
	}
	if a.Lead != "The Godfather is a 1972 American epic gangster film.\n\nIt is widely regarded as one of the greatest films of all time." {
		t.Errorf("lead: %q", a.Lead)
	}
	var heads []string
	for _, s := range a.Sections {
		heads = append(heads, s.Heading)
	}
	if !slices.Equal(heads, []string{"Production", "Development", "Casting", "Reception"}) {
		t.Errorf("sections: %q", heads)
	}
	if a.Sections[1].Level != 3 || a.Sections[1].Text != "Paramount bought the rights before the novel was published." {
		t.Errorf("development: %+v", a.Sections[1])
	}
	for _, s := range a.Sections {
		if strings.Contains(s.Text, "Spoilers") || strings.Contains(s.Text, "Brando as") {
			t.Errorf("the plot or the cast: %+v", s)
		}
	}
}

func TestTriviaHebrewAndOthers(t *testing.T) {
	he := "היט הוא סרט פשע משנת 1995.\n\n== עלילת הסרט ==\nשוד.\n\n== הפקה ==\nהסרט מבוסס על סרט טלוויזיה.\n\n== צוות שחקנים ==\nאל פצ'ינו\n\n== קישורים חיצוניים ==\nקישור"
	items := map[string]obj{
		"Q42198": film("tt0113277", map[string][]obj{"P840": {is("Q65")}, "P144": {is("Q1")}},
			map[string]string{"he": "https://he.wikipedia.org/wiki/%D7%94%D7%99%D7%98"}),
		"Q65": named("he:לוס אנג'לס", "en:Los Angeles"),
		"Q1":  named("en:L.A. Takedown"), // no Hebrew name: the English one
	}
	c, _ := wiki(t, items, map[string]string{"he:היט": he}, 0)
	all, err := c.Trivia(context.Background(), []string{"tt0113277"}, []string{"he", "en"})
	if err != nil {
		t.Fatal(err)
	}
	got := all["tt0113277"]["he"]
	if !slices.Equal(got.Facts, []provider.Fact{{Kind: "based-on", Value: "L.A. Takedown"}, {Kind: "set-in", Value: "לוס אנג'לס"}}) || got.Article == nil || got.Article.Title != "היט" {
		t.Fatalf("hebrew: %+v %+v", got.Facts, got.Article)
	}
	if got.Article.Lead != "היט הוא סרט פשע משנת 1995." || len(got.Article.Sections) != 1 || got.Article.Sections[0].Heading != "הפקה" {
		t.Errorf("hebrew article: %+v", got.Article)
	}
	// English from the same answer: its own names, and no article.
	if en := all["tt0113277"]["en"]; !slices.Equal(en.Facts, []provider.Fact{{Kind: "based-on", Value: "L.A. Takedown"}, {Kind: "set-in", Value: "Los Angeles"}}) || en.Article != nil {
		t.Errorf("english: %+v", en)
	}
	// A language without a list of sections to leave out keeps the lead.
	a := Split("fr", "Heat est un film.\n\n== Intrigue ==\nUn vol.")
	if a.Lead != "Heat est un film." || len(a.Sections) != 0 {
		t.Errorf("french: %+v", a)
	}
}

// TestTriviaBatches: 120 titles are three searches and three item
// requests, and their award names are asked for together.
func TestTriviaBatches(t *testing.T) {
	items := map[string]obj{"Q1": named("en:An award")}
	var ids []string
	for i := range 120 {
		id := fmt.Sprintf("tt%07d", i+1)
		ids = append(ids, id)
		items[fmt.Sprintf("Q%d", 1000+i)] = film(id, map[string][]obj{"P166": {is("Q1", 2000)}}, nil)
	}
	c, calls := wiki(t, items, nil, 0)
	got, err := c.Trivia(context.Background(), ids, []string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 120 || got["tt0000120"]["en"].Facts[0].Value != "An award" || *calls != 9 {
		t.Errorf("%d titles in %d requests", len(got), *calls)
	}
}

func TestTriviaNotFoundAndBusy(t *testing.T) {
	ctx := context.Background()
	c, _ := wiki(t, nil, nil, 0)
	if got, err := c.Trivia(ctx, []string{"tt0000001", `tt1" } #`}, []string{"en"}); err != nil || len(got) != 0 {
		t.Errorf("unknown titles: %v %v", got, err)
	}
	if _, err := c.Trivia(ctx, []string{"tt0068646"}, []string{`en"`}); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("bad language: %v", err)
	}
	// An article Wikipedia no longer has: the facts alone.
	godfather := map[string]obj{"Q47703": film("tt0068646", map[string][]obj{"P144": {is("Q5")}},
		map[string]string{"en": "https://en.wikipedia.org/wiki/Gone"}), "Q5": named("en:The Godfather")}
	c, _ = wiki(t, godfather, nil, 0)
	if got, err := c.Trivia(ctx, []string{"tt0068646"}, []string{"en"}); err != nil || len(got["tt0068646"]["en"].Facts) != 1 || got["tt0068646"]["en"].Article != nil {
		t.Errorf("no article: %+v %v", got, err)
	}
	// Busy twice, then answers; busy every time is ErrUnavailable.
	c, _ = wiki(t, godfather, nil, 2)
	if got, err := c.Trivia(ctx, []string{"tt0068646"}, []string{"en"}); err != nil || len(got["tt0068646"]["en"].Facts) != 1 {
		t.Errorf("after busy: %+v %v", got, err)
	}
	c, _ = wiki(t, godfather, nil, 99)
	if _, err := c.Trivia(ctx, []string{"tt0068646"}, []string{"en"}); !errors.Is(err, provider.ErrUnavailable) {
		t.Errorf("always busy: %v", err)
	}
}

func TestClip(t *testing.T) {
	long := strings.Repeat("A sentence here. ", 400)
	if got := clip(long, 1000); len(got) > 1000 || !strings.HasSuffix(got, ".") {
		t.Errorf("sentence cut: %d %q", len(got), got[len(got)-20:])
	}
	paras := strings.Repeat(strings.Repeat("word ", 30)+"\n", 20)
	if got := clip(paras, 1000); len(got) > 1000 || strings.HasSuffix(got, "wo") {
		t.Errorf("paragraph cut: %d", len(got))
	}
	if got := clip(strings.Repeat("א", 2000), 1001); !strings.HasSuffix(got, "…") || !utf8Valid(got) {
		t.Errorf("rune cut: %q", got[len(got)-8:])
	}
}

func utf8Valid(s string) bool { return strings.ToValidUTF8(s, "?") == s }

// TestRetryAfter: a 429 that says how long to wait is waited out, then
// asked again.
func TestRetryAfter(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write(answer(row{"imdb": "nm0000520", "article": "https://he.wikipedia.org/wiki/x"}))
	}))
	t.Cleanup(srv.Close)
	c := &Client{base: srv.URL, http: srv.Client(), log: slog.New(slog.DiscardHandler)}
	start := time.Now()
	ctx := context.Background()
	got, err := retry(ctx, c, func() (map[string]string, error) { return c.articles(ctx, []string{"nm0000520"}, "he") })
	if err != nil || got["nm0000520"] != "x" || calls != 2 || time.Since(start) < time.Second {
		t.Errorf("%+v %v after %d calls in %s", got, err, calls, time.Since(start))
	}
}
