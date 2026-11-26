// Package opensubtitles is the OpenSubtitles (REST API v1) subtitle
// provider, with a pool of accounts whose daily download quotas are counted
// in state.db.
//
// Settings in openkino.yaml:
//
//	provider_settings:
//	  opensubtitles:
//	    base_url: https://api.opensubtitles.com   # optional; tests point it at a fake
//	    accounts:
//	      - {api_key: ..., username: ..., password: ..., daily_limit: 20}
//	      - {api_key: ..., daily_limit: 2000}   # key only: no login
//
// An account with a username downloads logged in, on that user's quota. One
// with only an API key downloads without logging in, on the key's own quota:
// a subscription bought for an API key ("consumer") counts only so.
// Each download uses the account with the most quota left today; when every
// account is used up, DownloadSubtitle returns provider.ErrQuota.
package opensubtitles

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// Name is the provider's name in openkino.yaml.
const Name = "opensubtitles"

// DefaultBaseURL is the OpenSubtitles API host.
const DefaultBaseURL = "https://api.opensubtitles.com"

// userAgent identifies openkino, as the API requires.
const userAgent = "openkino v1"

// Factory registers the provider.
var Factory = provider.Factory{
	Name: Name,
	Caps: []string{provider.CapSubtitles},
	New:  func(d provider.Deps) (provider.Provider, error) { return New(d) },
}

// Settings is the opensubtitles block of provider_settings.
type Settings struct {
	BaseURL  string    `yaml:"base_url"`
	Accounts []Account `yaml:"accounts"`
}

// Account is one OpenSubtitles account: an API key, and a user to log in
// as, or none (key only).
type Account struct {
	APIKey     string `yaml:"api_key"`
	Username   string `yaml:"username"`
	Password   string `yaml:"password"`
	DailyLimit int    `yaml:"daily_limit"`
}

// KeyOnly reports whether the account has no user: it downloads with the
// API key alone.
func (a Account) KeyOnly() bool { return a.Username == "" && a.Password == "" }

// ID names the account in state.db's download counts and in messages: the
// username, or for a key-only account "key-" and a short hash of the key
// (never the key itself).
func (a Account) ID() string {
	if !a.KeyOnly() {
		return a.Username
	}
	sum := sha256.Sum256([]byte(a.APIKey))
	return "key-" + hex.EncodeToString(sum[:3])
}

// Client talks to OpenSubtitles.
type Client struct {
	base     string
	accounts []Account
	usage    state.AccountUsage
	http     *http.Client
	log      *slog.Logger
	sleep    func(ctx context.Context, d time.Duration) error

	mu     sync.Mutex
	tokens map[string]string // account → login token
	bases  map[string]string // account → the API host its login named (VIP users get their own)
	// spent are accounts the server says are out of quota today, or whose
	// login failed; they are skipped for the rest of the process.
	spent map[string]error
}

var (
	_ provider.SubtitleProvider = (*Client)(nil)
	_ provider.DownloadChecker  = (*Client)(nil)
)

// New creates a client from its settings. It needs at least one account and
// somewhere to count downloads.
func New(d provider.Deps) (*Client, error) {
	var s Settings
	if d.Settings != nil {
		if err := d.Settings.Decode(&s); err != nil {
			return nil, err
		}
	}
	const key = "provider_settings.opensubtitles"
	var problems []string
	if len(s.Accounts) == 0 {
		problems = append(problems, key+".accounts: list at least one account (https://www.opensubtitles.com/consumers)")
	}
	seen := map[string]bool{}
	for i, a := range s.Accounts {
		f := fmt.Sprintf("%s.accounts[%d]", key, i)
		if strings.TrimSpace(a.APIKey) == "" {
			problems = append(problems, f+".api_key: missing")
		}
		switch {
		case strings.TrimSpace(a.Username) == "" && a.Password != "":
			problems = append(problems, f+".username: missing (or leave out the password too, for a key-only account)")
		case a.Username != "" && strings.TrimSpace(a.Password) == "":
			problems = append(problems, f+".password: missing")
		}
		if a.DailyLimit < 1 {
			problems = append(problems, fmt.Sprintf("%s.daily_limit: must be at least 1, got %d", f, a.DailyLimit))
		}
		if seen[a.ID()] {
			what := fmt.Sprintf("username: %q", a.Username)
			if a.KeyOnly() {
				what = "api_key: this key"
			}
			problems = append(problems, fmt.Sprintf("%s.%s is listed twice", f, what))
		}
		seen[a.ID()] = true
	}
	base := DefaultBaseURL
	if s.BaseURL != "" {
		u, err := url.Parse(s.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			problems = append(problems, fmt.Sprintf("%s.base_url: %q is not an http(s) URL", key, s.BaseURL))
		}
		base = strings.TrimSuffix(s.BaseURL, "/")
	}
	if d.Usage == nil {
		problems = append(problems, "opensubtitles needs state.db to count downloads")
	}
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "; "))
	}
	hc := d.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	log := d.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Client{
		base: base, accounts: s.Accounts, usage: d.Usage, http: hc, log: log, sleep: sleepCtx,
		tokens: map[string]string{}, bases: map[string]string{}, spent: map[string]error{},
	}, nil
}

// Name implements provider.Provider.
func (c *Client) Name() string { return Name }

// apiError is a non-2xx answer.
type apiError struct {
	status  int
	text    string
	message string
}

func (e *apiError) Error() string {
	if e.message != "" {
		return e.text + ": " + e.message
	}
	return e.text
}

const maxAttempts = 3

// call sends one API request and decodes a 2xx JSON answer into out. It
// retries 429 and 5xx; other statuses come back as *apiError.
func (c *Client) call(ctx context.Context, method, path string, query url.Values, body any, apiKey, token string, out any) error {
	return c.callAt(ctx, c.base, method, path, query, body, apiKey, token, out)
}

// callAt is call on another host of the API (an account's, from its login).
func (c *Client) callAt(ctx context.Context, base, method, path string, query url.Values, body any, apiKey, token string, out any) error {
	u := base + path
	if len(query) > 0 {
		// Sorted, lower-case parameters avoid the API's redirects.
		u += "?" + query.Encode()
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 1; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Api-Key", apiKey)
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		wait, err := c.do(ctx, req, out)
		if err == nil || wait == 0 {
			if err != nil {
				return fmt.Errorf("opensubtitles: %s %s: %w", method, path, err)
			}
			return nil
		}
		if attempt == maxAttempts {
			return fmt.Errorf("opensubtitles: %s %s: %w (after %d attempts)", method, path, err, maxAttempts)
		}
		if err := c.sleep(ctx, wait); err != nil {
			return err
		}
	}
}

// do sends req once. A non-zero wait means the error is worth retrying.
func (c *Client) do(ctx context.Context, req *http.Request, out any) (time.Duration, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return time.Second, fmt.Errorf("%w: %w", err, provider.ErrUnavailable)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return 0, fmt.Errorf("reading the response: %w: %w", err, provider.ErrUnavailable)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if err := json.Unmarshal(data, out); err != nil {
			return 0, fmt.Errorf("unexpected response: %w: %w", err, provider.ErrUnavailable)
		}
		return 0, nil
	}
	var msg struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &msg)
	e := &apiError{status: resp.StatusCode, text: resp.Status, message: msg.Message}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return retryAfter(resp), e
	}
	return 0, e
}

func retryAfter(resp *http.Response) time.Duration {
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s >= 0 && s <= 60 {
		return time.Duration(s) * time.Second
	}
	return time.Second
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

// status returns the HTTP status of an API error, 0 for anything else.
func status(err error) int {
	if e, ok := errors.AsType[*apiError](err); ok {
		return e.status
	}
	return 0
}

// classify maps an API error to the provider errors callers check.
func classify(err error) error {
	switch status(err) {
	case 0:
		if errors.Is(err, provider.ErrUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: %w", err, provider.ErrUnavailable)
	case http.StatusNotFound:
		return fmt.Errorf("%w: %w", err, provider.ErrNotFound)
	default:
		return fmt.Errorf("%w: %w", err, provider.ErrUnavailable)
	}
}

// loginBase is the API base an account uses after logging in: the host the
// login named ("vip-api.opensubtitles.com" for VIP users), when openkino
// talks to the real API and the host is one of OpenSubtitles'; else base.
func loginBase(base, named string) string {
	host := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(named, "https://"), "http://"), "/")
	if base != DefaultBaseURL || host == "" || strings.ContainsAny(host, "/:@?#") || !strings.HasSuffix(host, ".opensubtitles.com") {
		return base
	}
	return "https://" + host
}
