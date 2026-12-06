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

	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/provider"
)

// row is one SPARQL answer row: field → value.
type row map[string]string

func answer(rows ...row) []byte {
	var b []map[string]map[string]string
	for _, r := range rows {
		m := map[string]map[string]string{}
		for k, v := range r {
			m[k] = map[string]string{"type": "literal", "value": v}
			if i := strings.LastIndex(v, "@"); k == "l" && i > 0 { // a name in a language: "Heat@en"
				m[k] = map[string]string{"type": "literal", "value": v[:i], "xml:lang": v[i+1:]}
			}
		}
		b = append(b, m)
	}
	out, _ := json.Marshal(map[string]any{"results": map[string]any{"bindings": b}})
	return out
}

// fake answers each list by a word of its query; busy says how many
// times a list is turned away first.
func fake(t *testing.T, answers map[string][]byte, busy map[string]int) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sparql" || r.Header.Get("User-Agent") != userAgent || r.Header.Get("Accept") != "application/sparql-results+json" {
			t.Errorf("request: %s %s %v", r.Method, r.URL.Path, r.Header)
		}
		q := r.URL.Query().Get("query")
		for key, body := range answers {
			if strings.Contains(q, key) {
				if busy[key] > 0 {
					busy[key]--
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				_, _ = w.Write(body)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return &Client{base: srv.URL, http: srv.Client(), log: slog.New(slog.DiscardHandler)}
}

func TestCurated(t *testing.T) {
	answers := map[string][]byte{
		// Best Picture: the year it won, else the film's first release;
		// a row per release date; people and an odd id are skipped.
		"wd:Q102427. OPTIONAL": answer(
			row{"imdb": "tt0068646", "when": "1973-03-27T00:00:00Z", "pub": "1972-03-15T00:00:00Z"},
			row{"imdb": "tt0068646", "when": "1973-03-27T00:00:00Z", "pub": "1972-03-24T00:00:00Z"},
			row{"imdb": "tt0071562", "pub": "1974-12-12T00:00:00Z"},
			row{"imdb": "tt0099685", "when": "1991-03-25T00:00:00Z"},
			row{"imdb": "nm0000338", "when": "1980-01-01T00:00:00Z"},
		),
		// Criterion: by spine number, the lowest when a film has several;
		// one with no number is left out.
		"P12279": answer(
			row{"imdb": "tt0083190", "n": "679"},
			row{"imdb": "tt0047478", "n": "2"},
			row{"imdb": "tt0047478", "n": "999"},
			row{"imdb": "tt0050083", "n": "12"},
			row{"imdb": "tt0000001"},
		),
		"Q179808": answer(), // nothing: no list
	}
	busy := map[string]int{"P12279": 2}
	c := fake(t, answers, busy)
	got, err := c.Curated(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	by := map[string][]string{}
	for _, l := range got {
		by[l.ID] = l.IMDb
	}
	if len(by) != 2 {
		t.Errorf("lists: %v", by)
	}
	if want := []string{"tt0099685", "tt0071562", "tt0068646"}; !slices.Equal(by["oscar-best-picture"], want) {
		t.Errorf("best picture: %v, want %v", by["oscar-best-picture"], want)
	}
	if want := []string{"tt0047478", "tt0050083", "tt0083190"}; !slices.Equal(by["criterion"], want) {
		t.Errorf("criterion (asked again when busy): %v, want %v", by["criterion"], want)
	}
}

func TestCuratedFails(t *testing.T) {
	// Busy every time: the list is left out after Tries; with no list at
	// all, the error says the service is unavailable.
	c := fake(t, map[string][]byte{"P12279": answer(row{"imdb": "tt0083190", "n": "679"})}, map[string]int{"P12279": Tries})
	if _, err := c.Curated(context.Background()); !errors.Is(err, provider.ErrUnavailable) {
		t.Errorf("busy: %v", err)
	}
	// A service that has none of the lists: not found.
	c = fake(t, nil, nil)
	if _, err := c.Curated(context.Background()); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("none: %v", err)
	}
}

func TestQueries(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range Lists {
		q := l.Query()
		if seen[l.id] || strings.Contains(q, "\n") || !strings.Contains(q, "wdt:P345") {
			t.Errorf("%s: %s", l.id, q)
		}
		seen[l.id] = true
	}
}

func TestNewBaseURL(t *testing.T) {
	for _, tt := range []struct {
		url  string
		want string
		bad  bool
	}{
		{"", DefaultBaseURL, false},
		{"http://127.0.0.1:9/", "http://127.0.0.1:9", false},
		{"ftp://x", "", true},
	} {
		var d provider.Deps
		if tt.url != "" {
			d.Settings = settings(t, "base_url: "+tt.url)
		}
		c, err := New(d)
		if (err != nil) != tt.bad || err == nil && c.base != tt.want {
			t.Errorf("%q: %v %+v", tt.url, err, c)
		}
	}
}

// settings parses a wikidata block the way openkino.yaml is parsed.
func settings(t *testing.T, block string) provider.Settings {
	t.Helper()
	cfg, err := config.Parse(config.FileName, []byte("languages: {subtitles: [he]}\nprovider_settings:\n  wikidata: {"+block+"}\n"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.ProviderSettingsFor(Name)
}
