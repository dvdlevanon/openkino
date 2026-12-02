// Package imdb is the IMDb datasets provider: the ratings outside lists
// (Shelves) are made from. IMDb publishes them as gzipped TSV files, free
// for personal and non-commercial use: title.ratings (votes and rating)
// and title.basics (kind, title, year). No key is needed.
//
// Settings in openkino.yaml (all optional):
//
//	provider_settings:
//	  imdb:
//	    base_url: https://datasets.imdbws.com   # tests point it at a fake
package imdb

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

// Name is the provider's name in openkino.yaml.
const Name = "imdb"

// DefaultBaseURL is where IMDb publishes its datasets.
const DefaultBaseURL = "https://datasets.imdbws.com"

// Factory registers the provider.
var Factory = provider.Factory{
	Name: Name,
	Caps: []string{provider.CapLists},
	New:  func(d provider.Deps) (provider.Provider, error) { return New(d) },
}

// Settings is the imdb block of provider_settings.
type Settings struct {
	BaseURL string `yaml:"base_url"`
}

// Client downloads the datasets.
type Client struct {
	base string
	http *http.Client
}

var _ provider.ListProvider = (*Client)(nil)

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
			return nil, fmt.Errorf("provider_settings.imdb.base_url: %q is not an http(s) URL", s.BaseURL)
		}
		base = strings.TrimSuffix(s.BaseURL, "/")
	}
	// The files are large (title.basics is some 200 MB): no overall
	// timeout, only for the connection, through the shared transport.
	hc := &http.Client{Timeout: 30 * time.Minute}
	if d.HTTP != nil {
		hc.Transport = d.HTTP.Transport
	}
	return &Client{base: base, http: hc}, nil
}

// Name implements provider.Provider.
func (c *Client) Name() string { return Name }

// Rated implements provider.ListProvider: the movies and series with at
// least minVotes votes, not adult, with their genres.
func (c *Client) Rated(ctx context.Context, minVotes int) ([]provider.Rated, error) {
	type rating struct {
		votes  int
		rating float64
	}
	ratings := map[string]rating{}
	err := c.each(ctx, "title.ratings.tsv.gz", 3, func(f []string) {
		votes, err := strconv.Atoi(f[2])
		if err != nil || votes < minVotes {
			return
		}
		r, err := strconv.ParseFloat(f[1], 64)
		if err != nil {
			return
		}
		ratings[f[0]] = rating{votes, r}
	})
	if err != nil {
		return nil, err
	}
	var out []provider.Rated
	err = c.each(ctx, "title.basics.tsv.gz", 9, func(f []string) {
		r, ok := ratings[f[0]]
		if !ok || f[4] == "1" {
			return
		}
		var kind string
		switch f[1] {
		case "movie":
			kind = meta.KindMovie
		case "tvSeries", "tvMiniSeries":
			kind = meta.KindSeries
		default:
			return
		}
		year, _ := strconv.Atoi(f[5]) // \N: unknown
		var genres []string
		if f[8] != `\N` && f[8] != "" {
			genres = strings.Split(f[8], ",")
		}
		out = append(out, provider.Rated{IMDb: f[0], Kind: kind, Title: f[2], Year: year, Votes: r.votes, Rating: r.rating,
			Genres: genres, Mini: f[1] == "tvMiniSeries"})
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("imdb: no rated titles: %w", provider.ErrNotFound)
	}
	return out, nil
}

// each downloads a gzipped TSV file and calls fn with each row (after the
// header) that has at least n fields.
func (c *Client) each(ctx context.Context, file string, n int, fn func([]string)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/"+file, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("imdb: %s: %w: %w", file, err, provider.ErrUnavailable)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("imdb: %s: %w", file, provider.ErrNotFound)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("imdb: %s: %s: %w", file, resp.Status, provider.ErrUnavailable)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return fmt.Errorf("imdb: %s: %w", file, err)
	}
	defer gz.Close()
	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		f := strings.Split(sc.Text(), "\t")
		if len(f) >= n {
			fn(f)
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("imdb: reading %s: %w: %w", file, err, provider.ErrUnavailable)
	}
	return nil
}
