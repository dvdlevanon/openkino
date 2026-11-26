package opensubtitles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/state"
	statesqlite "github.com/dvdlevanon/openkino/internal/store/state/sqlite"
	"github.com/dvdlevanon/openkino/internal/testkit"
	"github.com/dvdlevanon/openkino/internal/testkit/fakes"
)

var ctx = context.Background()

// settings parses an opensubtitles block the way openkino.yaml is parsed.
func settings(t *testing.T, block string) provider.Settings {
	t.Helper()
	cfg, err := config.Parse(config.FileName, []byte("languages: {subtitles: [he]}\nprovider_settings:\n  opensubtitles: "+block+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.ProviderSettingsFor(Name)
}

func account(user string, limit int) string {
	return fmt.Sprintf("{api_key: %s, username: %s, password: pw-%s, daily_limit: %d}", fakes.OpenSubtitlesAPIKey, user, user, limit)
}

func openState(t *testing.T) *statesqlite.Store {
	t.Helper()
	st, err := statesqlite.Open(ctx, filepath.Join(t.TempDir(), "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func newClient(t *testing.T, srv *fakes.Server, usage state.AccountUsage, accounts ...string) *Client {
	t.Helper()
	if len(accounts) == 0 {
		accounts = []string{account("user1", 20)}
	}
	block := fmt.Sprintf("{base_url: %s, accounts: [%s]}", srv.URL(), strings.Join(accounts, ", "))
	c, err := New(provider.Deps{Settings: settings(t, block), Usage: usage})
	if err != nil {
		t.Fatal(err)
	}
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

func TestNew(t *testing.T) {
	st := openState(t)
	tests := []struct {
		block, want string
	}{
		{"{}", "provider_settings.opensubtitles.accounts: list at least one account"},
		{"{accounts: [{username: u}]}", "accounts[0].api_key: missing; provider_settings.opensubtitles.accounts[0].password: missing; provider_settings.opensubtitles.accounts[0].daily_limit: must be at least 1, got 0"},
		{"{accounts: [" + account("u", 5) + ", " + account("u", 5) + "]}", `accounts[1].username: "u" is listed twice`},
		{"{base_url: 'ftp://x', accounts: [" + account("u", 5) + "]}", `base_url: "ftp://x" is not an http(s) URL`},
		{"{accounts: [{api_key: k, username: u, password: p, daily_limit: 5, vip: true}]}", `unknown key "vip"`},
		{"{accounts: [{api_key: k, password: p, daily_limit: 5}]}", "accounts[0].username: missing (or leave out the password too"},
		{"{accounts: [{api_key: k, daily_limit: 5}, {api_key: k, daily_limit: 9}]}", "accounts[1].api_key: this key is listed twice"},
	}
	for _, tt := range tests {
		_, err := New(provider.Deps{Settings: settings(t, tt.block), Usage: st})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("New(%s) = %v, want %q", tt.block, err, tt.want)
		}
	}
	_, err := New(provider.Deps{Settings: settings(t, "{accounts: ["+account("u", 5)+"]}")})
	if err == nil || !strings.Contains(err.Error(), "needs state.db") {
		t.Errorf("New without usage = %v", err)
	}
	c, err := New(provider.Deps{Settings: settings(t, "{accounts: ["+account("u", 5)+"]}"), Usage: st})
	if err != nil || c.base != DefaultBaseURL || c.Name() != Name {
		t.Errorf("New = %+v, %v", c, err)
	}
}

func TestSearchMovie(t *testing.T) {
	srv := fakes.OpenSubtitles(t)
	c := newClient(t, srv, openState(t))
	got, err := c.SearchSubtitles(ctx, provider.SubtitleQuery{
		Languages: []string{"he", "en"},
		OSHash:    "8e245d9679d31e12",
		IDs:       meta.IDs{IMDb: "tt0113277", TMDB: 949},
		Title:     "Heat",
		Year:      1995,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 101 was found by hash and by id: one result, a hash match, first.
	// The pt-BR one from the hash search is not a wanted language, and 105
	// shares the hash but is another title.
	want := []provider.SubtitleResult{
		{Provider: Name, ID: "101", Language: "en", ReleaseName: "Heat.1995.1080p.BluRay.x264-AMIABLE",
			FileName: "Heat.1995.1080p.BluRay.x264-AMIABLE.srt", FPS: 23.976, Downloads: 52000, HashMatch: true},
		{Provider: Name, ID: "102", Language: "he", ReleaseName: "Heat.1995.720p.BluRay.x264",
			FileName: "Heat.1995.720p.BluRay.x264.heb.srt", FPS: 23.976, Downloads: 9000},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	reqs := srv.Requests()
	if len(reqs) != 2 {
		t.Fatalf("%d requests", len(reqs))
	}
	for _, r := range reqs {
		if r.Query.Get("languages") != "en,he" || r.Header.Get("User-Agent") != userAgent {
			t.Errorf("request %s %v %v", r.Path, r.Query, r.Header)
		}
	}
	if reqs[0].Query.Get("moviehash") == "" || reqs[1].Query.Get("imdb_id") != "113277" {
		t.Errorf("searches: %v then %v", reqs[0].Query, reqs[1].Query)
	}

	// Regional variants count as their language.
	got, err = c.SearchSubtitles(ctx, provider.SubtitleQuery{Languages: []string{"pt"}, OSHash: "8e245d9679d31e12"})
	if err != nil || len(got) != 1 || got[0].ID != "103" || got[0].Language != "pt" {
		t.Errorf("pt search = %+v, %v", got, err)
	}
}

func TestSearchReadsEveryPage(t *testing.T) {
	srv := fakes.OpenSubtitles(t)
	c := newClient(t, srv, openState(t))
	got, err := c.SearchSubtitles(ctx, provider.SubtitleQuery{Languages: []string{"he"}, IDs: meta.IDs{TMDB: 949}})
	if err != nil || len(got) != 2 || got[0].ID != "111" || got[1].ID != "112" {
		t.Errorf("SearchSubtitles = %+v, %v", got, err)
	}
	reqs := srv.Requests()
	if len(reqs) != 2 || reqs[0].Query.Has("page") || reqs[1].Query.Get("page") != "2" {
		t.Errorf("requests: %+v", reqs)
	}
}

func TestHashMatchesOfOtherTitlesAreDropped(t *testing.T) {
	srv := fakes.OpenSubtitles(t)
	c := newClient(t, srv, openState(t))
	// Without an id the hash is all there is to go by.
	got, err := c.SearchSubtitles(ctx, provider.SubtitleQuery{Languages: []string{"en"}, OSHash: "8e245d9679d31e12"})
	if err != nil || len(got) != 2 {
		t.Fatalf("hash only = %+v, %v", got, err)
	}
	for _, q := range []provider.SubtitleQuery{
		{Languages: []string{"en"}, OSHash: "8e245d9679d31e12", IDs: meta.IDs{IMDb: "tt0113277"}},
		{Languages: []string{"en"}, OSHash: "8e245d9679d31e12", IDs: meta.IDs{TMDB: 949}},
	} {
		got, err := c.SearchSubtitles(ctx, q)
		if err != nil || len(got) != 1 || got[0].ID != "101" || !got[0].HashMatch {
			t.Errorf("SearchSubtitles(%+v) = %+v, %v", q.IDs, got, err)
		}
	}
	// The other file is an episode: it counts for that episode only.
	vikings := func(season, number int) provider.SubtitleQuery {
		return provider.SubtitleQuery{Languages: []string{"en"}, OSHash: "8e245d9679d31e12",
			IDs: meta.IDs{IMDb: "tt2306299"}, Season: season, Number: number}
	}
	if got, _ := c.SearchSubtitles(ctx, vikings(2, 1)); len(got) != 1 || got[0].ID != "105" || !got[0].HashMatch {
		t.Errorf("Vikings S02E01 = %+v", got)
	}
	if got, err := c.SearchSubtitles(ctx, vikings(2, 2)); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Vikings S02E02 = %+v, %v", got, err)
	}
}

// A release-name search finds other titles with alike names; with the
// title's id known, only results that are it (or name no title) count.
func TestReleaseNameResultsOfOtherTitlesAreDropped(t *testing.T) {
	srv := fakes.OpenSubtitles(t)
	c := newClient(t, srv, openState(t))
	q := provider.SubtitleQuery{Languages: []string{"he"}, ReleaseName: "Black.Creek.2017.1080p.AMZN.WEB-DL.DDP.2.0.H.264-OnlyWeb"}
	got, err := c.SearchSubtitles(ctx, q)
	if err != nil || len(got) != 3 {
		t.Fatalf("no id known, all three: %+v, %v", got, err)
	}
	q.IDs = meta.IDs{IMDb: "tt5940448"}
	got, err = c.SearchSubtitles(ctx, q)
	ids := []string{}
	for _, r := range got {
		ids = append(ids, r.ID)
	}
	slices.Sort(ids)
	if err != nil || !slices.Equal(ids, []string{"402", "403"}) {
		t.Errorf("with the id: %v, %v (Black Butterfly is 401)", ids, err)
	}
}

func TestSearchEpisode(t *testing.T) {
	srv := fakes.OpenSubtitles(t)
	c := newClient(t, srv, openState(t))
	got, err := c.SearchSubtitles(ctx, provider.SubtitleQuery{
		Languages: []string{"he", "en"}, IDs: meta.IDs{IMDb: "tt0903747"}, Season: 1, Number: 4,
	})
	// The English one comes in two parts and is skipped.
	if err != nil || len(got) != 1 || got[0].ID != "201" || got[0].Language != "he" {
		t.Errorf("SearchSubtitles = %+v, %v", got, err)
	}
}

func TestSearchFallsBackToReleaseName(t *testing.T) {
	srv := fakes.OpenSubtitles(t)
	c := newClient(t, srv, openState(t))
	q := provider.SubtitleQuery{Languages: []string{"he"}, IDs: meta.IDs{IMDb: "tt9999999"}, ReleaseName: "Home.Video.2019.1080p.WEB-DL"}
	got, err := c.SearchSubtitles(ctx, q)
	if err != nil || len(got) != 1 || got[0].ID != "301" || got[0].FPS != 25 {
		t.Errorf("SearchSubtitles = %+v, %v", got, err)
	}
	if n := len(srv.Requests()); n != 2 {
		t.Errorf("%d requests, want id then release name", n)
	}

	q.ReleaseName = ""
	if _, err := c.SearchSubtitles(ctx, q); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("SearchSubtitles(nothing) = %v", err)
	}
	if _, err := c.SearchSubtitles(ctx, provider.SubtitleQuery{IDs: q.IDs}); err == nil {
		t.Error("search without languages succeeded")
	}
}

// readAll reads what an open call returned: readAll(t)(c.DownloadSubtitle(…)).
func readAll(t *testing.T) func(io.ReadCloser, error) []byte {
	return func(rc io.ReadCloser, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
}

func TestDownload(t *testing.T) {
	srv := fakes.OpenSubtitles(t)
	st := openState(t)
	c := newClient(t, srv, st)

	got := readAll(t)(c.DownloadSubtitle(ctx, provider.SubtitleResult{Provider: Name, ID: "101"}))
	want, _ := os.ReadFile(testkit.Testdata(t, "subs", "en.utf8.srt"))
	if string(got) != string(want) {
		t.Errorf("downloaded %d bytes, want %d", len(got), len(want))
	}
	// Bytes come through untouched (this one is windows-1255).
	got = readAll(t)(c.DownloadSubtitle(ctx, provider.SubtitleResult{Provider: Name, ID: "102"}))
	want, _ = os.ReadFile(testkit.Testdata(t, "subs", "he.cp1255.srt"))
	if string(got) != string(want) {
		t.Errorf("downloaded %d bytes, want %d", len(got), len(want))
	}

	used, err := st.UsageToday(ctx)
	if err != nil || !reflect.DeepEqual(used, map[string]int{"user1": 2}) {
		t.Errorf("usage %v, %v", used, err)
	}
	logins := 0
	for _, r := range srv.Requests() {
		if r.Path == "/api/v1/login" {
			logins++
			var body map[string]string
			if err := json.Unmarshal(r.Body, &body); err != nil || body["username"] != "user1" || body["password"] != "pw-user1" {
				t.Errorf("login body %s", r.Body)
			}
		}
		if r.Path == "/api/v1/download" && r.Header.Get("Authorization") != "Bearer fake-user-token" {
			t.Errorf("download without the token: %v", r.Header)
		}
	}
	if logins != 1 {
		t.Errorf("%d logins, want 1 (the token is kept)", logins)
	}

	if _, err := c.DownloadSubtitle(ctx, provider.SubtitleResult{ID: "abc"}); err == nil {
		t.Error("bad file id accepted")
	}
}

// quotaServer plays the login and download endpoints with per-account
// server-side quotas and records who downloaded.
type quotaServer struct {
	srv *fakes.Server

	mu          sync.Mutex
	limit       map[string]int // the server's own count; defaults to unlimited
	used        map[string]int
	badPassword map[string]bool
	expireOnce  map[string]bool // reject the next download with 401, as for an expired token
	logins      map[string]int
	downloads   []string
}

func newQuotaServer(t *testing.T) *quotaServer {
	q := &quotaServer{
		srv:   fakes.OpenSubtitles(t),
		limit: map[string]int{}, used: map[string]int{}, badPassword: map[string]bool{},
		expireOnce: map[string]bool{}, logins: map[string]int{},
	}
	reply := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	q.srv.Handle(http.MethodPost, "/api/v1/login", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		q.mu.Lock()
		defer q.mu.Unlock()
		q.logins[body.Username]++
		if q.badPassword[body.Username] || body.Password != "pw-"+body.Username {
			reply(w, 401, map[string]any{"message": "Error, invalid username/password combination", "status": 401})
			return
		}
		reply(w, 200, map[string]any{"token": "tok-" + body.Username, "status": 200})
	})
	q.srv.Handle(http.MethodPost, "/api/v1/download", func(w http.ResponseWriter, r *http.Request) {
		user := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer tok-")
		q.mu.Lock()
		defer q.mu.Unlock()
		if q.expireOnce[user] {
			delete(q.expireOnce, user)
			reply(w, 401, map[string]any{"message": "invalid token", "status": 401})
			return
		}
		limit, ok := q.limit[user]
		if !ok {
			limit = 1000
		}
		if q.used[user] >= limit {
			reply(w, 406, map[string]any{"message": fmt.Sprintf("You have downloaded your allowed %d subtitles for 24h. Your quota will be renewed in 5 hours", limit)})
			return
		}
		q.used[user]++
		q.downloads = append(q.downloads, user)
		reply(w, 200, map[string]any{"link": q.srv.URL() + "/files/101.srt", "remaining": limit - q.used[user], "requests": q.used[user]})
	})
	return q
}

func (q *quotaServer) took() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	d := q.downloads
	q.downloads = nil
	return d
}

func download(c *Client) error {
	rc, err := c.DownloadSubtitle(ctx, provider.SubtitleResult{Provider: Name, ID: "101"})
	if err == nil {
		rc.Close()
	}
	return err
}

func TestRotation(t *testing.T) {
	q := newQuotaServer(t)
	st := openState(t)
	c := newClient(t, q.srv, st, account("a", 2), account("b", 3), account("c", 1))

	// Each download uses the account with the most quota left; ties go to
	// the first in the config.
	for range 6 {
		if err := download(c); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := q.took(), []string{"b", "a", "b", "a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("accounts used %v, want %v", got, want)
	}
	used, _ := st.UsageToday(ctx)
	if !reflect.DeepEqual(used, map[string]int{"a": 2, "b": 3, "c": 1}) {
		t.Errorf("usage %v", used)
	}

	// Everything is used up: ErrQuota, without asking the server.
	before := len(q.srv.Requests())
	err := download(c)
	if !errors.Is(err, provider.ErrQuota) || errors.Is(err, provider.ErrUnavailable) {
		t.Errorf("download = %v, want ErrQuota only", err)
	}
	if err == nil || !strings.Contains(err.Error(), "a: 2 of 2 downloads used today") {
		t.Errorf("message %q", err)
	}
	if n := len(q.srv.Requests()); n != before {
		t.Errorf("%d requests after the quota ran out", n-before)
	}
	for user, n := range q.logins {
		if n != 1 {
			t.Errorf("%s logged in %d times", user, n)
		}
	}
}

func TestQuotaIsSharedThroughStateDB(t *testing.T) {
	q := newQuotaServer(t)
	st := openState(t)
	// Two clients, as the CLI and the server would be, sharing state.db.
	cli := newClient(t, q.srv, st, account("a", 1))
	server := newClient(t, q.srv, st, account("a", 1))
	if err := download(cli); err != nil {
		t.Fatal(err)
	}
	if err := download(server); !errors.Is(err, provider.ErrQuota) {
		t.Errorf("second client = %v, want ErrQuota", err)
	}
	if got := q.took(); len(got) != 1 {
		t.Errorf("downloads %v", got)
	}
}

func TestServerSaysQuotaUsedUp(t *testing.T) {
	q := newQuotaServer(t)
	c := newClient(t, q.srv, openState(t), account("a", 10), account("b", 5))
	// Our count says a has room; the server disagrees (used elsewhere).
	q.limit["a"] = 0
	for range 2 {
		if err := download(c); err != nil {
			t.Fatal(err)
		}
	}
	if got := q.took(); !reflect.DeepEqual(got, []string{"b", "b"}) {
		t.Errorf("accounts used %v", got)
	}
	// a is not asked again in this process.
	n := 0
	for _, r := range q.srv.Requests() {
		if r.Path == "/api/v1/download" && r.Header.Get("Authorization") == "Bearer tok-a" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("a asked %d times", n)
	}
	q.limit["b"] = 2
	if err := download(c); !errors.Is(err, provider.ErrQuota) || errors.Is(err, provider.ErrUnavailable) {
		t.Errorf("download = %v, want ErrQuota", err)
	}
}

func TestBadLogin(t *testing.T) {
	q := newQuotaServer(t)
	c := newClient(t, q.srv, openState(t), account("a", 10), account("b", 5))
	q.badPassword["a"] = true
	for range 2 {
		if err := download(c); err != nil {
			t.Fatal(err)
		}
	}
	if got := q.took(); !reflect.DeepEqual(got, []string{"b", "b"}) {
		t.Errorf("accounts used %v", got)
	}
	if q.logins["a"] != 1 {
		t.Errorf("a tried to log in %d times", q.logins["a"])
	}
	// No account can log in: unavailable (fix the config), not a quota.
	q.badPassword["b"] = true
	c = newClient(t, q.srv, openState(t), account("b", 5))
	err := download(c)
	if !errors.Is(err, provider.ErrUnavailable) || errors.Is(err, provider.ErrQuota) {
		t.Errorf("download = %v, want ErrUnavailable", err)
	}
	if err == nil || !strings.Contains(err.Error(), "invalid username/password") {
		t.Errorf("message %q", err)
	}
}

func TestExpiredTokenIsRenewed(t *testing.T) {
	q := newQuotaServer(t)
	c := newClient(t, q.srv, openState(t), account("a", 10))
	if err := download(c); err != nil {
		t.Fatal(err)
	}
	q.expireOnce["a"] = true
	if err := download(c); err != nil {
		t.Fatal(err)
	}
	if q.logins["a"] != 2 || len(q.took()) != 2 {
		t.Errorf("logins %d", q.logins["a"])
	}
}

func TestRetriesAndErrors(t *testing.T) {
	srv := fakes.OpenSubtitles(t)
	c := newClient(t, srv, openState(t))
	calls := 0
	srv.Handle(http.MethodGet, "/api/v1/subtitles", func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusTooManyRequests)
	})
	_, err := c.SearchSubtitles(ctx, provider.SubtitleQuery{Languages: []string{"he"}, IDs: meta.IDs{IMDb: "tt0113277"}})
	if !errors.Is(err, provider.ErrUnavailable) || calls != maxAttempts {
		t.Errorf("search = %v after %d calls", err, calls)
	}
	if strings.Contains(err.Error(), fakes.OpenSubtitlesAPIKey) {
		t.Errorf("API key in %q", err)
	}
}

func TestRegistered(t *testing.T) {
	srv := fakes.OpenSubtitles(t)
	st := openState(t)
	reg, err := provider.NewRegistry(Factory)
	if err != nil {
		t.Fatal(err)
	}
	s := settings(t, fmt.Sprintf("{base_url: %s, accounts: [%s]}", srv.URL(), account("user1", 20)))
	set, err := reg.Build(map[string][]string{provider.CapSubtitles: {Name}},
		func(string) provider.Deps { return provider.Deps{Settings: s, Usage: st} }, nil)
	if err != nil {
		t.Fatal(err)
	}
	found, err := set.Subtitles.SearchSubtitles(ctx, provider.SubtitleQuery{Languages: []string{"he"}, IDs: meta.IDs{IMDb: "tt0113277"}})
	if err != nil || len(found) != 1 || found[0].ID != "102" {
		t.Fatalf("search = %+v, %v", found, err)
	}
	got := readAll(t)(set.Subtitles.DownloadSubtitle(ctx, found[0]))
	if !strings.Contains(string(got), "00:00:") {
		t.Errorf("downloaded %q", got)
	}
}

// TestKeyOnlyAccount: an account with only an API key downloads without
// logging in (on the key's own quota, as a subscription bought for a key
// counts), and is counted under a name that never shows the key.
func TestKeyOnlyAccount(t *testing.T) {
	q := newQuotaServer(t)
	st := openState(t)
	keyOnly := fmt.Sprintf("{api_key: %s, daily_limit: 2}", fakes.OpenSubtitlesAPIKey)
	c := newClient(t, q.srv, st, keyOnly, account("a", 1))
	for range 3 {
		if err := download(c); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := q.took(), []string{"", "", "a"}; !reflect.DeepEqual(got, want) { // "": no Authorization
		t.Errorf("downloads by %q, want %q", got, want)
	}
	if q.logins[""] != 0 || q.logins["a"] != 1 {
		t.Errorf("logins %v", q.logins)
	}
	id := c.accounts[0].ID()
	used, _ := st.UsageToday(ctx)
	if !strings.HasPrefix(id, "key-") || len(id) != len("key-")+6 || strings.Contains(id, fakes.OpenSubtitlesAPIKey) || used[id] != 2 || used["a"] != 1 {
		t.Errorf("counted as %q: %v", id, used)
	}
	err := download(c)
	if !errors.Is(err, provider.ErrQuota) || !strings.Contains(err.Error(), id+": 2 of 2 downloads used today") || strings.Contains(err.Error(), fakes.OpenSubtitlesAPIKey) {
		t.Errorf("used up: %v", err)
	}
}

// TestLoginBase: after logging in, downloads go to the host the login
// named (VIP users get their own), only for OpenSubtitles' own hosts and
// only against the real API (never away from a test's fake).
func TestLoginBase(t *testing.T) {
	for _, tt := range []struct{ base, named, want string }{
		{DefaultBaseURL, "vip-api.opensubtitles.com", "https://vip-api.opensubtitles.com"},
		{DefaultBaseURL, "https://vip-api.opensubtitles.com/", "https://vip-api.opensubtitles.com"},
		{DefaultBaseURL, "api.opensubtitles.com", "https://api.opensubtitles.com"},
		{DefaultBaseURL, "", DefaultBaseURL},
		{DefaultBaseURL, "evil.example.com", DefaultBaseURL},
		{DefaultBaseURL, "x.opensubtitles.com@evil.example.com", DefaultBaseURL},
		{DefaultBaseURL, "opensubtitles.com.evil.example", DefaultBaseURL},
		{"http://127.0.0.1:9999", "vip-api.opensubtitles.com", "http://127.0.0.1:9999"},
	} {
		if got := loginBase(tt.base, tt.named); got != tt.want {
			t.Errorf("loginBase(%q, %q) = %q, want %q", tt.base, tt.named, got, tt.want)
		}
	}
}

// TestCanDownload: it tells whether a download is left without asking the
// server or spending one.
func TestCanDownload(t *testing.T) {
	q := newQuotaServer(t)
	st := openState(t)
	c := newClient(t, q.srv, st, account("a", 1))
	if err := c.CanDownload(ctx); err != nil {
		t.Fatalf("before: %v", err)
	}
	if err := download(c); err != nil {
		t.Fatal(err)
	}
	before := len(q.srv.Requests())
	err := c.CanDownload(ctx)
	if !errors.Is(err, provider.ErrQuota) || !strings.Contains(err.Error(), "a: 1 of 1 downloads used today") {
		t.Errorf("after: %v", err)
	}
	if n := len(q.srv.Requests()); n != before {
		t.Errorf("%d requests to the server", n-before)
	}
	if used, _ := st.UsageToday(ctx); used["a"] != 1 {
		t.Errorf("usage %v", used)
	}
}
