package opensubtitles

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/provider"
)

type searchResponse struct {
	TotalPages int `json:"total_pages"`
	Data       []struct {
		ID         string `json:"id"`
		Attributes struct {
			Language       string  `json:"language"`
			DownloadCount  int     `json:"download_count"`
			FPS            float64 `json:"fps"`
			MoviehashMatch bool    `json:"moviehash_match"`
			Release        string  `json:"release"`
			Feature        feature `json:"feature_details"`
			Files          []struct {
				FileID   int64  `json:"file_id"`
				FileName string `json:"file_name"`
			} `json:"files"`
		} `json:"attributes"`
	} `json:"data"`
}

// feature is the title a subtitle belongs to. IMDb ids are bare numbers.
type feature struct {
	IMDb       int64 `json:"imdb_id"`
	TMDB       int64 `json:"tmdb_id"`
	ParentIMDb int64 `json:"parent_imdb_id"`
	ParentTMDB int64 `json:"parent_tmdb_id"`
	Season     int   `json:"season_number"`
	Episode    int   `json:"episode_number"`
}

// maxPages caps how many result pages one search reads (50 per page). A
// popular title in two languages can fill two or three.
const maxPages = 5

// SearchSubtitles implements provider.SubtitleProvider. It searches by the
// source file's hash and by the title's ids and merges both (a file found by
// hash keeps HashMatch); only when neither finds anything does it search by
// release name. Multi-part (CD1/CD2) subtitles are skipped: the library has
// one file per video.
func (c *Client) SearchSubtitles(ctx context.Context, q provider.SubtitleQuery) ([]provider.SubtitleResult, error) {
	if len(q.Languages) == 0 {
		return nil, errors.New("opensubtitles: search needs at least one language")
	}
	langs := slices.Sorted(slices.Values(q.Languages))
	base := func() url.Values { return url.Values{"languages": {strings.Join(langs, ",")}} }

	var searches []search
	if q.OSHash != "" {
		v := base()
		v.Set("moviehash", q.OSHash)
		// The same hash can belong to other files: a hash match counts
		// only for the title being searched, when it is known.
		searches = append(searches, search{v, owns(q)})
	}
	if v := idQuery(q, base()); v != nil {
		searches = append(searches, search{v, nil})
	}

	var out []provider.SubtitleResult
	for _, s := range searches {
		if err := c.search(ctx, s, q.Languages, &out); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 && q.ReleaseName != "" {
		v := base()
		v.Set("query", strings.ToLower(q.ReleaseName))
		// A text search also finds other titles with alike names: when
		// the title is known, a result naming another title is dropped.
		if err := c.search(ctx, search{v, unlessOther(q)}, q.Languages, &out); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("opensubtitles: no subtitles in %s: %w", strings.Join(langs, ", "), provider.ErrNotFound)
	}
	// Hash matches first, then the most downloaded.
	slices.SortStableFunc(out, func(a, b provider.SubtitleResult) int {
		if a.HashMatch != b.HashMatch {
			if a.HashMatch {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.Downloads, a.Downloads)
	})
	return out, nil
}

// idQuery adds the title's (or, for an episode, the series') id to v, or
// returns nil when there is none. The API takes IMDb ids as bare numbers.
func idQuery(q provider.SubtitleQuery, v url.Values) url.Values {
	imdb := ""
	if ids.IsIMDbTitle(q.IDs.IMDb) {
		imdb = strings.TrimLeft(strings.TrimPrefix(q.IDs.IMDb, "tt"), "0")
	}
	prefix := ""
	if q.Number > 0 {
		prefix = "parent_"
		v.Set("season_number", strconv.Itoa(q.Season))
		v.Set("episode_number", strconv.Itoa(q.Number))
	}
	switch {
	case imdb != "":
		v.Set(prefix+"imdb_id", imdb)
	case q.IDs.TMDB != 0:
		v.Set(prefix+"tmdb_id", strconv.FormatInt(q.IDs.TMDB, 10))
	default:
		return nil
	}
	return v
}

// owns reports whether a result belongs to the title (or episode) q is
// for; nil when q names no id and anything goes.
func owns(q provider.SubtitleQuery) func(feature) bool {
	var imdb int64
	if ids.IsIMDbTitle(q.IDs.IMDb) {
		imdb, _ = strconv.ParseInt(strings.TrimPrefix(q.IDs.IMDb, "tt"), 10, 64)
	}
	tmdb := q.IDs.TMDB
	if imdb == 0 && tmdb == 0 {
		return nil
	}
	same := func(i, t int64) bool { return (imdb != 0 && i == imdb) || (tmdb != 0 && t == tmdb) }
	if q.Number > 0 {
		return func(f feature) bool {
			return same(f.ParentIMDb, f.ParentTMDB) && f.Season == q.Season && f.Episode == q.Number
		}
	}
	return func(f feature) bool { return same(f.IMDb, f.TMDB) }
}

// unlessOther is owns, except that a result naming no title at all is
// kept: nothing shows it is wrong. nil when q names no id.
func unlessOther(q provider.SubtitleQuery) func(feature) bool {
	own := owns(q)
	if own == nil {
		return nil
	}
	return func(f feature) bool {
		return (f.IMDb == 0 && f.TMDB == 0 && f.ParentIMDb == 0 && f.ParentTMDB == 0) || own(f)
	}
}

// search is one search's query and, if set, the filter its results pass.
type search struct {
	query url.Values
	keep  func(feature) bool
}

// search runs s, reading up to maxPages pages, and adds the results in
// wanted languages to out.
func (c *Client) search(ctx context.Context, s search, want []string, out *[]provider.SubtitleResult) error {
	for page := 1; page <= maxPages; page++ {
		v := s.query
		if page > 1 {
			v = maps.Clone(s.query)
			v.Set("page", strconv.Itoa(page))
		}
		var resp searchResponse
		if err := c.call(ctx, http.MethodGet, "/api/v1/subtitles", v, nil, c.accounts[0].APIKey, "", &resp); err != nil {
			return classify(err)
		}
		c.add(resp, s.keep, want, out)
		if page >= resp.TotalPages {
			return nil
		}
	}
	return nil
}

func (c *Client) add(resp searchResponse, keep func(feature) bool, want []string, out *[]provider.SubtitleResult) {
	for _, d := range resp.Data {
		a := d.Attributes
		// "pt-BR" and "zh-CN" are regional variants of ISO 639-1 codes.
		language, _, _ := strings.Cut(strings.ToLower(a.Language), "-")
		if len(a.Files) != 1 || !slices.Contains(want, language) || (keep != nil && !keep(a.Feature)) {
			continue
		}
		r := provider.SubtitleResult{
			Provider:    Name,
			ID:          strconv.FormatInt(a.Files[0].FileID, 10),
			Language:    language,
			ReleaseName: a.Release,
			FileName:    a.Files[0].FileName,
			FPS:         a.FPS,
			Downloads:   a.DownloadCount,
			HashMatch:   a.MoviehashMatch,
		}
		if i := slices.IndexFunc(*out, func(x provider.SubtitleResult) bool { return x.ID == r.ID }); i >= 0 {
			(*out)[i].HashMatch = (*out)[i].HashMatch || r.HashMatch
			continue
		}
		*out = append(*out, r)
	}
}

// DownloadSubtitle implements provider.SubtitleProvider. It counts the
// download against the account with the most quota left today (in
// state.db, so the CLI and the server share the count) and moves on to the
// next account when the server says one is used up or its login fails.
// A counted download whose request then fails stays counted, which errs on
// the side of not going over the limit.
func (c *Client) DownloadSubtitle(ctx context.Context, r provider.SubtitleResult) (io.ReadCloser, error) {
	fileID, err := strconv.ParseInt(r.ID, 10, 64)
	if err != nil || fileID <= 0 {
		return nil, fmt.Errorf("opensubtitles: %q is not a file id", r.ID)
	}
	tried := map[string]bool{}
	for {
		acct, err := c.reserve(ctx, tried)
		if err != nil {
			return nil, err
		}
		tried[acct.ID()] = true
		link, err := c.requestLink(ctx, acct, fileID)
		if err == nil {
			return c.fetch(ctx, link)
		}
		switch status(err) {
		case http.StatusNotAcceptable: // the server says this account's quota is used up
			c.markSpent(acct, fmt.Errorf("%w: %w", err, provider.ErrQuota))
		case http.StatusUnauthorized, http.StatusForbidden: // bad password or API key
			c.markSpent(acct, classify(err))
		default:
			return nil, classify(err)
		}
		c.log.Warn("opensubtitles account unusable, trying the next", "account", acct.ID(), "err", err)
	}
}

// reserve picks the usable account with the most quota left and counts one
// download against it. Another process may take the last download first,
// so a failed reservation moves on to the next account.
func (c *Client) reserve(ctx context.Context, tried map[string]bool) (Account, error) {
	used, err := c.usage.UsageToday(ctx)
	if err != nil {
		return Account{}, fmt.Errorf("opensubtitles: reading download counts: %w", err)
	}
	c.mu.Lock()
	var candidates []Account
	var reasons []error
	for _, a := range c.accounts {
		switch {
		case c.spent[a.ID()] != nil:
			reasons = append(reasons, fmt.Errorf("%s: %w", a.ID(), c.spent[a.ID()]))
		case tried[a.ID()]:
		case used[a.ID()] >= a.DailyLimit:
			reasons = append(reasons, fmt.Errorf("%s: %d of %d downloads used today: %w", a.ID(), used[a.ID()], a.DailyLimit, provider.ErrQuota))
		default:
			candidates = append(candidates, a)
		}
	}
	c.mu.Unlock()
	slices.SortStableFunc(candidates, func(a, b Account) int {
		return cmp.Compare(b.DailyLimit-used[b.ID()], a.DailyLimit-used[a.ID()])
	})
	for _, a := range candidates {
		ok, err := c.usage.ReserveDownload(ctx, a.ID(), a.DailyLimit)
		if err != nil {
			return Account{}, fmt.Errorf("opensubtitles: counting a download: %w", err)
		}
		if ok {
			return a, nil
		}
		reasons = append(reasons, fmt.Errorf("%s: daily limit of %d reached: %w", a.ID(), a.DailyLimit, provider.ErrQuota))
	}
	return Account{}, &noAccountError{reasons: reasons}
}

// CanDownload implements provider.DownloadChecker: nil when an account
// has a download left today by openkino's count and the server has not
// said otherwise; else the reasons, as reserve gives them.
func (c *Client) CanDownload(ctx context.Context) error {
	used, err := c.usage.UsageToday(ctx)
	if err != nil {
		return fmt.Errorf("opensubtitles: reading download counts: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var reasons []error
	for _, a := range c.accounts {
		switch {
		case c.spent[a.ID()] != nil:
			reasons = append(reasons, fmt.Errorf("%s: %w", a.ID(), c.spent[a.ID()]))
		case used[a.ID()] >= a.DailyLimit:
			reasons = append(reasons, fmt.Errorf("%s: %d of %d downloads used today: %w", a.ID(), used[a.ID()], a.DailyLimit, provider.ErrQuota))
		default:
			return nil
		}
	}
	return &noAccountError{reasons: reasons}
}

// noAccountError means no account can download now. It is ErrQuota when
// every account is out of quota, and ErrUnavailable when some failed for
// another reason (such as a bad password).
type noAccountError struct {
	reasons []error
}

func (e *noAccountError) Error() string {
	parts := make([]string, len(e.reasons))
	for i, r := range e.reasons {
		parts[i] = r.Error()
	}
	return "opensubtitles: no account can download: " + strings.Join(parts, "; ")
}

func (e *noAccountError) Is(target error) bool {
	switch target {
	case provider.ErrQuota:
		return len(e.reasons) > 0 && !e.Is(provider.ErrUnavailable)
	case provider.ErrUnavailable:
		for _, r := range e.reasons {
			if !errors.Is(r, provider.ErrQuota) {
				return true
			}
		}
	}
	return false
}

func (c *Client) markSpent(a Account, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.spent[a.ID()] = err
	delete(c.tokens, a.ID())
	delete(c.bases, a.ID())
}

// requestLink asks for a download link. A rejected token is renewed once
// (a key-only account has none: its 401 is the answer).
func (c *Client) requestLink(ctx context.Context, a Account, fileID int64) (string, error) {
	for attempt := 1; ; attempt++ {
		token, err := c.token(ctx, a)
		if err != nil {
			return "", err
		}
		var resp struct {
			Link      string `json:"link"`
			Remaining int    `json:"remaining"`
		}
		c.mu.Lock()
		base := cmp.Or(c.bases[a.ID()], c.base)
		c.mu.Unlock()
		err = c.callAt(ctx, base, http.MethodPost, "/api/v1/download", nil, map[string]int64{"file_id": fileID}, a.APIKey, token, &resp)
		if status(err) == http.StatusUnauthorized && attempt == 1 && !a.KeyOnly() {
			c.mu.Lock()
			delete(c.tokens, a.ID())
			c.mu.Unlock()
			continue
		}
		if err != nil {
			return "", err
		}
		if resp.Link == "" {
			return "", fmt.Errorf("opensubtitles: no download link for file %d: %w", fileID, provider.ErrUnavailable)
		}
		if resp.Remaining <= 0 {
			// That was the account's last download for today, by the server's count.
			c.markSpent(a, fmt.Errorf("the server says no downloads are left today: %w", provider.ErrQuota))
		}
		return resp.Link, nil
	}
}

// token logs in once per account and keeps the token for the process. A
// key-only account downloads without logging in: "" and no error.
func (c *Client) token(ctx context.Context, a Account) (string, error) {
	if a.KeyOnly() {
		return "", nil
	}
	c.mu.Lock()
	t := c.tokens[a.ID()]
	c.mu.Unlock()
	if t != "" {
		return t, nil
	}
	var resp struct {
		Token   string `json:"token"`
		BaseURL string `json:"base_url"`
	}
	err := c.call(ctx, http.MethodPost, "/api/v1/login", nil,
		map[string]string{"username": a.Username, "password": a.Password}, a.APIKey, "", &resp)
	if err != nil {
		return "", fmt.Errorf("logging in as %s: %w", a.Username, err)
	}
	if resp.Token == "" {
		return "", fmt.Errorf("opensubtitles: logging in as %s: no token: %w", a.Username, provider.ErrUnavailable)
	}
	c.mu.Lock()
	c.tokens[a.ID()] = resp.Token
	c.bases[a.ID()] = loginBase(c.base, resp.BaseURL)
	c.mu.Unlock()
	return resp.Token, nil
}

// fetch downloads the subtitle file from the link the API gave.
func (c *Client) fetch(ctx context.Context, link string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("opensubtitles: fetching %s: %w: %w", link, err, provider.ErrUnavailable)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, classify(fmt.Errorf("opensubtitles: fetching %s: %w", link, &apiError{status: resp.StatusCode, text: resp.Status}))
	}
	return resp.Body, nil
}
