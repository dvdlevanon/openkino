// Package tmdb is the TMDB (API v3) provider: metadata, artwork, and
// people and companies.
//
// Settings in openkino.yaml:
//
//	provider_settings:
//	  tmdb:
//	    api_key: <TMDB API key (v3)>
//	    base_url: https://api.themoviedb.org   # optional; tests point it at a fake
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dvdlevanon/openkino/internal/provider"
)

// Name is the provider's name in openkino.yaml.
const Name = "tmdb"

// DefaultBaseURL is TMDB's API host.
const DefaultBaseURL = "https://api.themoviedb.org"

// Factory registers the provider.
var Factory = provider.Factory{
	Name: Name,
	Caps: []string{provider.CapMetadata, provider.CapArtwork, provider.CapPeople},
	New:  func(d provider.Deps) (provider.Provider, error) { return New(d) },
}

// Settings is the tmdb block of provider_settings.
type Settings struct {
	APIKey  string `yaml:"api_key"`
	BaseURL string `yaml:"base_url"`
}

// Client talks to TMDB.
type Client struct {
	key  string
	base string
	http *http.Client
	// sleep waits between retries; tests make it instant.
	sleep func(ctx context.Context, d time.Duration) error

	mu        sync.Mutex
	imageBase string // from /configuration, fetched once
}

var (
	_ provider.MetadataProvider = (*Client)(nil)
	_ provider.ArtworkProvider  = (*Client)(nil)
	_ provider.PeopleProvider   = (*Client)(nil)
)

// New creates a client from its settings.
func New(d provider.Deps) (*Client, error) {
	var s Settings
	if d.Settings != nil {
		if err := d.Settings.Decode(&s); err != nil {
			return nil, err
		}
	}
	if s.APIKey == "" {
		return nil, errors.New("provider_settings.tmdb.api_key: missing (get one at https://www.themoviedb.org/settings/api)")
	}
	base := DefaultBaseURL
	if s.BaseURL != "" {
		u, err := url.Parse(s.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("provider_settings.tmdb.base_url: %q is not an http(s) URL", s.BaseURL)
		}
		base = strings.TrimSuffix(s.BaseURL, "/")
	}
	hc := d.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{key: s.APIKey, base: base, http: hc, sleep: sleepCtx}, nil
}

// Name implements provider.Provider.
func (c *Client) Name() string { return Name }

const maxAttempts = 3

// get fetches an API path into out. 404 is provider.ErrNotFound; bad keys,
// rate limits that outlast the retries, server and network errors are
// provider.ErrUnavailable. The API key never appears in errors.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	q := url.Values{}
	for k, v := range query {
		q[k] = v
	}
	q.Set("api_key", c.key)
	u := c.base + path + "?" + q.Encode()

	for attempt := 1; ; attempt++ {
		err := c.try(ctx, u, out)
		var r *retryError
		if !errors.As(err, &r) {
			if err != nil {
				return fmt.Errorf("tmdb: GET %s: %w", path, err)
			}
			return nil
		}
		if attempt == maxAttempts {
			return fmt.Errorf("tmdb: GET %s: %w (after %d attempts)", path, r.err, maxAttempts)
		}
		if err := c.sleep(ctx, r.wait); err != nil {
			return err
		}
	}
}

// retryError is a failure worth retrying after wait.
type retryError struct {
	err  error
	wait time.Duration
}

func (e *retryError) Error() string { return e.err.Error() }

func (c *Client) try(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// url.Error holds the URL, and with it the API key.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return &retryError{err: fmt.Errorf("%w: %w", err, provider.ErrUnavailable), wait: time.Second}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("reading the response: %w: %w", err, provider.ErrUnavailable)
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("unexpected response: %w: %w", err, provider.ErrUnavailable)
		}
		return nil
	case resp.StatusCode == http.StatusNotFound:
		return provider.ErrNotFound
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%s (check provider_settings.tmdb.api_key): %w", statusText(resp, body), provider.ErrUnavailable)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return &retryError{err: fmt.Errorf("%s: %w", statusText(resp, body), provider.ErrUnavailable), wait: retryAfter(resp)}
	default:
		return fmt.Errorf("%s: %w", statusText(resp, body), provider.ErrUnavailable)
	}
}

func statusText(resp *http.Response, body []byte) string {
	var e struct {
		Message string `json:"status_message"`
	}
	if json.Unmarshal(body, &e) == nil && e.Message != "" {
		return resp.Status + ": " + e.Message
	}
	return resp.Status
}

func retryAfter(resp *http.Response) time.Duration {
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s >= 0 && s <= 60 {
		return time.Duration(s) * time.Second
	}
	return 2 * time.Second
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// imageURL turns a TMDB image path into a full URL of the original size.
func (c *Client) imageURL(ctx context.Context, path string) (string, error) {
	c.mu.Lock()
	base := c.imageBase
	c.mu.Unlock()
	if base == "" {
		var cfg struct {
			Images struct {
				SecureBaseURL string `json:"secure_base_url"`
			} `json:"images"`
		}
		if err := c.get(ctx, "/3/configuration", nil, &cfg); err != nil {
			return "", err
		}
		if cfg.Images.SecureBaseURL == "" {
			return "", fmt.Errorf("tmdb: /3/configuration has no image base URL: %w", provider.ErrUnavailable)
		}
		base = strings.TrimSuffix(cfg.Images.SecureBaseURL, "/") + "/"
		c.mu.Lock()
		c.imageBase = base
		c.mu.Unlock()
	}
	return base + "original/" + strings.TrimPrefix(path, "/"), nil
}

func (c *Client) image(ctx context.Context, path string, width, height int) (*provider.Image, error) {
	if path == "" {
		return nil, nil
	}
	u, err := c.imageURL(ctx, path)
	if err != nil {
		return nil, err
	}
	return &provider.Image{Provider: Name, URL: u, Width: width, Height: height}, nil
}

// Fetch implements provider.ImageFetcher.
func (c *Client) Fetch(ctx context.Context, img provider.Image) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, img.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("tmdb: fetching %s: %w: %w", img.URL, err, provider.ErrUnavailable)
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp.Body, nil
	case http.StatusNotFound:
		resp.Body.Close()
		return nil, fmt.Errorf("tmdb: fetching %s: %w", img.URL, provider.ErrNotFound)
	default:
		resp.Body.Close()
		return nil, fmt.Errorf("tmdb: fetching %s: %s: %w", img.URL, resp.Status, provider.ErrUnavailable)
	}
}
