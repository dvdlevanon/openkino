package logx

import (
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// SlowCall is how long an outside call takes before its line says slow.
// Slowness alone is no warning: some services (Wikidata) are always slow.
const SlowCall = 5 * time.Second

// MaxValue is how much of a query parameter's value a line shows: a long
// one (a SPARQL query) is cut, so a line stays readable.
const MaxValue = 120

// Transport logs every outside HTTP call (TMDB, OpenSubtitles…) once its
// body is read or closed: method, URL with secrets taken out, status,
// time and size, the query readable and each long value cut. Failures
// are warnings.
func Transport(base http.RoundTripper, log *slog.Logger) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &transport{base: base, log: log}
}

type transport struct {
	base http.RoundTripper
	log  *slog.Logger
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := t.base.RoundTrip(req)
	call := req.Method + " " + logURL(req.URL)
	if err != nil {
		t.log.Warn(call, "err", err, "took", time.Since(start))
		return nil, err
	}
	resp.Body = &loggedBody{ReadCloser: resp.Body, done: func(n int64, rerr error) {
		took := time.Since(start)
		level := slog.LevelInfo
		if resp.StatusCode >= 400 || rerr != nil {
			level = slog.LevelWarn
		}
		args := []any{"status", resp.StatusCode, "took", took, "size", Size(n)}
		if rerr != nil {
			args = append(args, "err", rerr)
		}
		if took >= SlowCall {
			args = append(args, "slow", true)
		}
		t.log.Log(req.Context(), level, call, args...)
	}}
	return resp, nil
}

// loggedBody counts what is read and reports once, at EOF or Close.
type loggedBody struct {
	io.ReadCloser
	n    int64
	once sync.Once
	done func(n int64, err error)
}

func (b *loggedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n += int64(n)
	switch {
	case err == io.EOF:
		b.once.Do(func() { b.done(b.n, nil) })
	case err != nil:
		b.once.Do(func() { b.done(b.n, err) })
	}
	return n, err
}

func (b *loggedBody) Close() error {
	b.once.Do(func() { b.done(b.n, nil) })
	return b.ReadCloser.Close()
}

// logURL is u for a log line: secrets out, the query unescaped, and each
// value past MaxValue characters cut.
func logURL(u *url.URL) string {
	r, err := url.Parse(RedactURL(u))
	if err != nil || r.RawQuery == "" {
		return RedactURL(u)
	}
	q := r.Query()
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		for _, v := range q[k] {
			if rs := []rune(v); len(rs) > MaxValue {
				v = string(rs[:MaxValue]) + "…"
			}
			parts = append(parts, k+"="+v)
		}
	}
	r.RawQuery = ""
	return r.String() + "?" + strings.Join(parts, "&")
}

// reSecret matches query parameters that hold a secret.
var reSecret = regexp.MustCompile(`(?i)(key|token|secret|password|passwd|auth)`)

// RedactURL is u as text with secret query values (api_key, token…) and
// any user:password replaced by "REDACTED".
func RedactURL(u *url.URL) string {
	c := *u
	if c.User != nil {
		c.User = url.User("REDACTED")
	}
	if c.RawQuery != "" {
		q := c.Query()
		for k := range q {
			if reSecret.MatchString(k) {
				q.Set(k, "REDACTED")
			}
		}
		c.RawQuery = q.Encode()
	}
	return c.String()
}
