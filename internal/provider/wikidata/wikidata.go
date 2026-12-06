// Package wikidata is the Wikidata provider: curated lists (an award's
// winners, a film collection) from Wikidata's query service, free (CC0)
// and with no key. Each list is one SPARQL query; the films come back as
// IMDb ids, in the list's own order.
//
// Settings in openkino.yaml (all optional):
//
//	provider_settings:
//	  wikidata:
//	    base_url: https://query.wikidata.org   # tests point it at a fake
package wikidata

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/provider"
)

// Name is the provider's name in openkino.yaml.
const Name = "wikidata"

// DefaultBaseURL is Wikidata's query service.
const DefaultBaseURL = "https://query.wikidata.org"

// DefaultAPIURL is Wikidata's own site, whose API (/w/api.php) reads
// items without the query service's limit on work.
const DefaultAPIURL = "https://www.wikidata.org"

// DefaultWikipediaURL is where each language's Wikipedia is.
const DefaultWikipediaURL = "https://{lang}.wikipedia.org"

// userAgent names openkino, as Wikidata asks of every client.
const userAgent = "openkino (https://github.com/dvdlevanon/openkino)"

// Factory registers the provider.
var Factory = provider.Factory{
	Name: Name,
	Caps: []string{provider.CapCurated, provider.CapTrivia, provider.CapBios},
	New:  func(d provider.Deps) (provider.Provider, error) { return New(d) },
}

// Settings is the wikidata block of provider_settings.
type Settings struct {
	BaseURL string `yaml:"base_url"`
	// WikipediaURL is where a language's Wikipedia is, {lang} standing
	// for the language: https://{lang}.wikipedia.org by default.
	WikipediaURL string `yaml:"wikipedia_url"`
	// APIURL is Wikidata's site, whose API trivia reads:
	// https://www.wikidata.org by default.
	APIURL string `yaml:"api_url"`
}

// How a list is ordered.
const (
	newest = iota // by the year it was given (or the film's), newest first
	spine         // by its spine number, first first
)

// A list and the SPARQL that finds its films (?f), with ?when the year it
// was given and ?n its number in the collection, when it has them.
type list struct {
	id    string
	where string
	order int
}

// award is the films that won an award, with the year they won it.
func award(item string) string {
	return fmt.Sprintf("?f p:P166 ?s. ?s ps:P166 wd:%s. OPTIONAL { ?s pq:P585 ?when }", item)
}

// Lists are the curated lists, in the order the Shelves page shows them.
var Lists = []list{
	{"oscar-best-picture", award("Q102427"), newest},
	{"oscar-nominees", "{ ?f p:P1411 ?s. ?s ps:P1411 wd:Q102427. } UNION { ?f p:P166 ?s. ?s ps:P166 wd:Q102427. } OPTIONAL { ?s pq:P585 ?when }", newest},
	{"oscar-international", award("Q105304"), newest},
	{"oscar-animated", award("Q106800"), newest},
	{"palme-dor", award("Q179808"), newest},
	{"golden-lion", award("Q209459"), newest},
	{"golden-bear", award("Q154590"), newest},
	{"criterion", "?f wdt:P12279 ?n.", spine},
	{"film-registry", "?f p:P361 ?s. ?s ps:P361 wd:Q823422. OPTIONAL { ?s pq:P580 ?when }", newest},
}

// Query is a list's SPARQL: one line, the same each time (tests match it).
func (l list) Query() string {
	return `SELECT ?imdb ?when ?pub ?n WHERE { ` + l.where +
		` ?f wdt:P345 ?imdb. FILTER(STRSTARTS(?imdb, "tt")) OPTIONAL { ?f wdt:P577 ?pub } }`
}

// Client queries Wikidata.
type Client struct {
	base  string
	api   string // Wikidata's API site
	wiki  string // Wikipedia, with {lang}
	http  *http.Client
	log   *slog.Logger
	pause time.Duration // before trying a list again
	// currency is the ISO code of each currency item met (one client
	// is used by one step at a time).
	currency map[string]string
}

// Tries is how many times a list is asked for before it is left out: the
// query service turns busy clients away for a while.
const Tries = 3

var (
	_ provider.CuratedProvider = (*Client)(nil)
	_ provider.TriviaProvider  = (*Client)(nil)
)

// New creates a client from its settings.
func New(d provider.Deps) (*Client, error) {
	var s Settings
	if d.Settings != nil {
		if err := d.Settings.Decode(&s); err != nil {
			return nil, err
		}
	}
	base := DefaultBaseURL
	if s.BaseURL != "" {
		u, err := url.Parse(s.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("provider_settings.wikidata.base_url: %q is not an http(s) URL", s.BaseURL)
		}
		base = strings.TrimSuffix(s.BaseURL, "/")
	}
	// The query service gives a query up to a minute.
	wiki := DefaultWikipediaURL
	if s.WikipediaURL != "" {
		u, err := url.Parse(strings.ReplaceAll(s.WikipediaURL, "{lang}", "en"))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || !strings.Contains(s.WikipediaURL, "{lang}") {
			return nil, fmt.Errorf("provider_settings.wikidata.wikipedia_url: %q is not an http(s) URL with {lang} in it", s.WikipediaURL)
		}
		wiki = strings.TrimSuffix(s.WikipediaURL, "/")
	}
	api := DefaultAPIURL
	if s.APIURL != "" {
		u, err := url.Parse(s.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("provider_settings.wikidata.api_url: %q is not an http(s) URL", s.APIURL)
		}
		api = strings.TrimSuffix(s.APIURL, "/")
	}
	hc := &http.Client{Timeout: 2 * time.Minute}
	if d.HTTP != nil {
		hc.Transport = d.HTTP.Transport
	}
	log := d.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Client{base: base, api: api, wiki: wiki, http: hc, log: log, pause: 10 * time.Second}, nil
}

// Name implements provider.Provider.
func (c *Client) Name() string { return Name }

// Curated implements provider.CuratedProvider: each list in Lists that
// has films. A list that fails Tries times is left out; when none has
// films, the first failure is the error (not found when there is none).
func (c *Client) Curated(ctx context.Context) ([]provider.Curated, error) {
	var out []provider.Curated
	var first error
	for _, l := range Lists {
		ids, err := retry(ctx, c, func() ([]string, error) { return c.list(ctx, l) })
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			if !errors.Is(err, provider.ErrNotFound) {
				c.log.Warn("wikidata: a list failed", "list", l.id, "err", err)
				first = cmp.Or(first, err)
			}
			continue
		}
		if len(ids) > 0 {
			out = append(out, provider.Curated{ID: l.id, IMDb: ids})
		}
	}
	if len(out) == 0 {
		return nil, cmp.Or(first, fmt.Errorf("wikidata: no lists: %w", provider.ErrNotFound))
	}
	return out, nil
}

// results is the SPARQL JSON results format, as far as it is used.
type results struct {
	Results struct {
		Bindings []map[string]struct {
			Value string `json:"value"`
			Lang  string `json:"xml:lang"`
		} `json:"bindings"`
	} `json:"results"`
}

// list runs a list's query and orders its films.
func (c *Client) list(ctx context.Context, l list) ([]string, error) {
	var r results
	if err := c.get(ctx, c.base+"/sparql?"+url.Values{"query": {l.Query()}}.Encode(), "application/sparql-results+json", &r); err != nil {
		return nil, fmt.Errorf("wikidata: %s: %w", l.id, err)
	}

	// A film comes in a row per date and number: keep the latest year
	// given, the earliest release and the lowest number.
	type film struct{ when, pub, n int }
	films := map[string]*film{}
	for _, b := range r.Results.Bindings {
		id := b["imdb"].Value
		if !strings.HasPrefix(id, "tt") {
			continue
		}
		f := films[id]
		if f == nil {
			f = &film{n: -1}
			films[id] = f
		}
		if y := year(b["when"].Value); y > f.when {
			f.when = y
		}
		if y := year(b["pub"].Value); y > 0 && (f.pub == 0 || y < f.pub) {
			f.pub = y
		}
		if n, err := strconv.Atoi(b["n"].Value); err == nil && (f.n < 0 || n < f.n) {
			f.n = n
		}
	}
	ids := make([]string, 0, len(films))
	for id, f := range films {
		if l.order == spine && f.n < 0 {
			continue // in the collection without a number: not on its shelf
		}
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		fa, fb := films[a], films[b]
		if l.order == spine {
			return cmp.Or(cmp.Compare(fa.n, fb.n), cmp.Compare(a, b))
		}
		return cmp.Or(cmp.Compare(cmp.Or(fb.when, fb.pub), cmp.Or(fa.when, fa.pub)), cmp.Compare(a, b))
	})
	return ids, nil
}

// year is the year of an xsd:dateTime ("1995-03-27T00:00:00Z"); 0 when
// there is none.
func year(s string) int {
	if len(s) < 5 || s[4] != '-' {
		return 0
	}
	y, err := strconv.Atoi(s[:4])
	if err != nil {
		return 0
	}
	return y
}

// maxWait is the longest wait for a busy service that is taken as asked.
const maxWait = 5 * time.Minute

// busy is a service asking to be left alone a while (429, 503), and for
// how long when it says.
type busy struct {
	status string
	wait   time.Duration
}

func (b *busy) Error() string { return b.status }
func (b *busy) Unwrap() error { return provider.ErrUnavailable }

// get fetches u as JSON into out. A 404 is ErrNotFound; no answer, any
// other status or a body that is not JSON is ErrUnavailable.
func (c *Client) get(ctx context.Context, u, accept string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", err, provider.ErrUnavailable)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return provider.ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable:
		b := &busy{status: resp.Status}
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			b.wait = min(time.Duration(s)*time.Second, maxWait)
		}
		return b
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%s: %w", resp.Status, provider.ErrUnavailable)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: %w", err, provider.ErrUnavailable)
	}
	return nil
}
