package wikidata

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/provider"
)

// wiki fakes Wikidata (one answer per IMDb id in the query) and each
// language's Wikipedia (one page text per title) under /<lang>.
func wiki(t *testing.T, answers map[string][]byte, pages map[string]string, busy int) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != userAgent {
			t.Errorf("user agent: %q", r.Header.Get("User-Agent"))
		}
		if busy > 0 {
			busy--
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path == "/sparql" {
			for id, body := range answers {
				if strings.Contains(r.URL.Query().Get("query"), `"`+id+`"`) {
					_, _ = w.Write(body)
					return
				}
			}
			_, _ = w.Write(answer())
			return
		}
		lang, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/w/api.php")
		q := r.URL.Query()
		if !ok || q.Get("prop") != "extracts" || q.Get("explaintext") != "1" || q.Get("formatversion") != "2" {
			t.Errorf("wikipedia request: %s", r.URL)
		}
		title := q.Get("titles")
		text, found := pages[lang+":"+title]
		page := map[string]any{"title": title, "extract": text}
		if !found {
			page = map[string]any{"title": title, "missing": true}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"query": map[string]any{"pages": []any{page}}})
	}))
	t.Cleanup(srv.Close)
	return &Client{base: srv.URL, wiki: srv.URL + "/{lang}", http: srv.Client(), log: slog.New(slog.DiscardHandler)}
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
	c := wiki(t, map[string][]byte{
		"tt0068646": answer(
			row{"kind": "award", "v": "Academy Award for Best Picture", "l": "Academy Award for Best Picture@en", "when": "1973-03-27T00:00:00Z"},
			row{"kind": "award", "v": "Golden Globe Award for Best Screenplay", "l": "Golden Globe Award for Best Screenplay@en", "when": "1973-01-01T00:00:00Z"},
			row{"kind": "nominated", "v": "Academy Award for Best Supporting Actor", "l": "Academy Award for Best Supporting Actor@en", "when": "1973-02-12T00:00:00Z"},
			row{"kind": "nominated", "v": "Academy Award for Best Supporting Actor", "l": "Academy Award for Best Supporting Actor@en", "when": "1973-02-12T00:00:00Z"}, // three actors, one line
			row{"kind": "award", "v": "National Board of Review: Top Ten Films", "l": "National Board of Review: Top Ten Films@en"},
			row{"kind": "based-on", "v": "The Godfather", "l": "The Godfather@en"},
			row{"kind": "filmed-in", "v": "Q99999999"}, // no name in any language asked: left out
			row{"kind": "followed-by", "v": "The Godfather Part II", "l": "The Godfather Part II@en"},
			row{"kind": "box-office", "amount": "+250000000", "cur": "USD"},
			row{"kind": "box-office", "amount": "+134966411", "cur": "USD"},
			row{"kind": "budget", "amount": "+6000000", "cur": "USD"},
			row{"kind": "article", "article": "https://en.wikipedia.org/wiki/The_Godfather"},
		),
	}, map[string]string{"en:The Godfather": godfatherText}, 0)
	all, err := c.Trivia(context.Background(), "tt0068646", []string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	got := all["en"]
	want := []provider.Fact{
		{Kind: "award", Value: "Academy Award for Best Picture", Year: 1973},
		{Kind: "award", Value: "Golden Globe Award for Best Screenplay", Year: 1973},
		{Kind: "award", Value: "National Board of Review: Top Ten Films"},
		{Kind: "nominated", Value: "Academy Award for Best Supporting Actor", Year: 1973},
		{Kind: "based-on", Value: "The Godfather"},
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
	c := wiki(t, map[string][]byte{
		"tt0113277": answer(
			row{"kind": "set-in", "v": "Q65", "l": "לוס אנג'לס@he"},
			row{"kind": "set-in", "v": "Q65", "l": "Los Angeles@en"},
			row{"kind": "based-on", "v": "Q1", "l": "L.A. Takedown@en"}, // no Hebrew name: the English one
			row{"kind": "article", "article": "https://he.wikipedia.org/wiki/%D7%94%D7%99%D7%98"},
		),
	}, map[string]string{"he:היט": he, "fr:Heat": "Heat est un film.\n\n== Production ==\nTourné à Los Angeles."}, 0)
	all, err := c.Trivia(context.Background(), "tt0113277", []string{"he", "en"})
	if err != nil {
		t.Fatal(err)
	}
	got := all["he"]
	if !slices.Equal(got.Facts, []provider.Fact{{Kind: "based-on", Value: "L.A. Takedown"}, {Kind: "set-in", Value: "לוס אנג'לס"}}) || got.Article == nil || got.Article.Title != "היט" {
		t.Fatalf("hebrew: %+v %+v", got.Facts, got.Article)
	}
	if got.Article.Lead != "היט הוא סרט פשע משנת 1995." || len(got.Article.Sections) != 1 || got.Article.Sections[0].Heading != "הפקה" {
		t.Errorf("hebrew article: %+v", got.Article)
	}
	// English from the same answer: its own names, and no article.
	if en := all["en"]; !slices.Equal(en.Facts, []provider.Fact{{Kind: "based-on", Value: "L.A. Takedown"}, {Kind: "set-in", Value: "Los Angeles"}}) || en.Article != nil {
		t.Errorf("english: %+v", en)
	}
	// A language without a list of sections to leave out keeps the lead.
	a := Split("fr", "Heat est un film.\n\n== Intrigue ==\nUn vol.")
	if a.Lead != "Heat est un film." || len(a.Sections) != 0 {
		t.Errorf("french: %+v", a)
	}
}

func TestTriviaNotFoundAndBusy(t *testing.T) {
	ctx := context.Background()
	c := wiki(t, nil, nil, 0)
	if _, err := c.Trivia(ctx, "tt0000001", []string{"en"}); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("unknown title: %v", err)
	}
	for _, bad := range [][2]string{{`tt1" } #`, "en"}, {"tt0068646", `en"`}} {
		if _, err := c.Trivia(ctx, bad[0], []string{bad[1]}); !errors.Is(err, provider.ErrNotFound) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	// An article Wikipedia no longer has: the facts alone.
	c = wiki(t, map[string][]byte{"tt0068646": answer(row{"kind": "based-on", "v": "Q1", "l": "The Godfather@en"},
		row{"kind": "article", "article": "https://en.wikipedia.org/wiki/Gone"})}, nil, 0)
	if got, err := c.Trivia(ctx, "tt0068646", []string{"en"}); err != nil || len(got["en"].Facts) != 1 || got["en"].Article != nil {
		t.Errorf("no article: %+v %v", got, err)
	}
	// Busy twice, then answers; busy every time is ErrUnavailable.
	c = wiki(t, map[string][]byte{"tt0068646": answer(row{"kind": "based-on", "v": "Q1", "l": "The Godfather@en"})}, nil, 2)
	if got, err := c.Trivia(ctx, "tt0068646", []string{"en"}); err != nil || len(got["en"].Facts) != 1 {
		t.Errorf("after busy: %+v %v", got, err)
	}
	c = wiki(t, nil, nil, 99)
	if _, err := c.Trivia(ctx, "tt0068646", []string{"en"}); !errors.Is(err, provider.ErrUnavailable) {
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
		_, _ = w.Write(answer(row{"kind": "based-on", "v": "Q1", "l": "The Godfather@en"}))
	}))
	t.Cleanup(srv.Close)
	c := &Client{base: srv.URL, wiki: srv.URL + "/{lang}", http: srv.Client(), log: slog.New(slog.DiscardHandler)}
	start := time.Now()
	got, err := c.Trivia(context.Background(), "tt0068646", []string{"en"})
	if err != nil || len(got["en"].Facts) != 1 || calls != 2 || time.Since(start) < time.Second {
		t.Errorf("%+v %v after %d calls in %s", got, err, calls, time.Since(start))
	}
}
