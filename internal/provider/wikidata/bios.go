package wikidata

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/provider"
)

// Batch sizes: people whose articles one SPARQL query looks for, and
// articles one Wikipedia request gives the leads of (its own limit).
const (
	BioQueryBatch   = 100
	BioExtractBatch = 20
)

// imdbPerson keeps what goes into a query to what it can be.
var imdbPerson = regexp.MustCompile(`^nm\d+$`)

// BiosQuery is the SPARQL query for the articles in language's Wikipedia
// about the people with these IMDb ids (sorted, so the query is the same
// for the same people).
func BiosQuery(imdbIDs []string, language string) string {
	ids := slices.Sorted(slices.Values(imdbIDs))
	vals := make([]string, len(ids))
	for i, id := range ids {
		vals[i] = `"` + id + `"`
	}
	return `SELECT ?imdb ?article WHERE { VALUES ?imdb { ` + strings.Join(vals, " ") + ` } ?p wdt:P345 ?imdb.` +
		` ?article schema:about ?p; schema:isPartOf <https://` + language + `.wikipedia.org/>. }`
}

// Bios implements provider.BioProvider: the lead of each person's article
// in language's Wikipedia, found through Wikidata by IMDb id; people with
// none are left out. A busy service is asked again, a little later, twice.
func (c *Client) Bios(ctx context.Context, imdbIDs []string, language string) (map[string]provider.Bio, error) {
	if !wikiLang.MatchString(language) {
		return nil, fmt.Errorf("wikidata: bios in %q: %w", language, provider.ErrNotFound)
	}
	var ids []string
	for _, id := range imdbIDs {
		if imdbPerson.MatchString(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	out := map[string]provider.Bio{}
	for batch := range slices.Chunk(ids, BioQueryBatch) {
		articles, err := retry(ctx, c, func() (map[string]string, error) { return c.articles(ctx, batch, language) })
		if err != nil {
			return nil, err
		}
		pages := make([]string, 0, len(articles))
		for _, page := range articles {
			pages = append(pages, page)
		}
		slices.Sort(pages)
		leads := map[string]string{}
		for part := range slices.Chunk(pages, BioExtractBatch) {
			got, err := retry(ctx, c, func() (map[string]string, error) { return c.leads(ctx, part, language) })
			if err != nil {
				return nil, err
			}
			for k, v := range got {
				leads[k] = v
			}
		}
		for id, page := range articles {
			if lead := leads[page]; lead != "" {
				out[id] = provider.Bio{Text: lead, Source: pageURL(language, page)}
			}
		}
	}
	return out, nil
}

// retry runs fn, and again while the service is busy: after the wait it
// asks for, else a little later each time.
func retry[T any](ctx context.Context, c *Client, fn func() (T, error)) (T, error) {
	v, err := fn()
	for try := 1; try < Tries && errors.Is(err, provider.ErrUnavailable); try++ {
		wait := c.pause * time.Duration(try)
		if b := (*busy)(nil); errors.As(err, &b) && b.wait > wait {
			wait = b.wait // the service said how long
		}
		c.log.Info("busy, asking again", "in", wait, "try", try+1, "of", Tries, "err", err)
		select {
		case <-ctx.Done():
			return v, ctx.Err()
		case <-time.After(wait):
		}
		v, err = fn()
	}
	return v, err
}

// articles finds the pages about these people in language's Wikipedia:
// IMDb id → page title. Wikidata not knowing them is none, not an error.
func (c *Client) articles(ctx context.Context, ids []string, language string) (map[string]string, error) {
	var r results
	err := c.get(ctx, c.base+"/sparql?"+url.Values{"query": {BiosQuery(ids, language)}}.Encode(), "application/sparql-results+json", &r)
	if errors.Is(err, provider.ErrNotFound) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("wikidata: articles about %d people in %s: %w", len(ids), language, err)
	}
	out := map[string]string{}
	for _, b := range r.Results.Bindings {
		if page := pageTitle(b["article"].Value); page != "" {
			out[b["imdb"].Value] = page
		}
	}
	return out, nil
}

// leads gives the plain-text leads of these pages (each named as asked,
// through Wikipedia's normalizing and redirects), each cut to LeadMax.
func (c *Client) leads(ctx context.Context, pages []string, language string) (map[string]string, error) {
	q := url.Values{"action": {"query"}, "prop": {"extracts"}, "exintro": {"1"}, "explaintext": {"1"},
		"exlimit": {fmt.Sprint(BioExtractBatch)}, "redirects": {"1"}, "format": {"json"}, "formatversion": {"2"},
		"titles": {strings.Join(pages, "|")}}
	var x struct {
		Query struct {
			Normalized []struct{ From, To string } `json:"normalized"`
			Redirects  []struct{ From, To string } `json:"redirects"`
			Pages      []struct {
				Title   string `json:"title"`
				Missing bool   `json:"missing"`
				Extract string `json:"extract"`
			} `json:"pages"`
		} `json:"query"`
	}
	err := c.get(ctx, strings.ReplaceAll(c.wiki, "{lang}", language)+"/w/api.php?"+q.Encode(), "application/json", &x)
	if errors.Is(err, provider.ErrNotFound) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("wikipedia: %d leads in %s: %w", len(pages), language, err)
	}
	byTitle := map[string]string{}
	for _, p := range x.Query.Pages {
		if !p.Missing {
			byTitle[p.Title] = clip(p.Extract, LeadMax)
		}
	}
	out := map[string]string{}
	for _, page := range pages {
		t := page
		for _, n := range x.Query.Normalized {
			if n.From == t {
				t = n.To
			}
		}
		for _, r := range x.Query.Redirects {
			if r.From == t {
				t = r.To
			}
		}
		if lead := byTitle[t]; lead != "" {
			out[page] = lead
		}
	}
	return out, nil
}

// pageTitle is the page a Wikipedia URL names, "" when it names none.
func pageTitle(link string) string {
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(u.Path, "/wiki/") {
		return ""
	}
	return strings.ReplaceAll(strings.TrimPrefix(u.Path, "/wiki/"), "_", " ")
}

// pageURL is a page's address on language's Wikipedia, for people to open.
func pageURL(language, page string) string {
	return "https://" + language + ".wikipedia.org/wiki/" + url.PathEscape(strings.ReplaceAll(page, " ", "_"))
}
