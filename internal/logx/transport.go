package logx

import (
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"time"
)

// SlowCall is how long an outside call takes before its line is a warning.
const SlowCall = 5 * time.Second

// Transport logs every outside HTTP call (TMDB, OpenSubtitles…) once its
// body is read or closed: method, URL with secrets taken out, status,
// time and size. Failures and slow calls are warnings.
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
	call := req.Method + " " + RedactURL(req.URL)
	if err != nil {
		t.log.Warn(call, "err", err, "took", time.Since(start))
		return nil, err
	}
	resp.Body = &loggedBody{ReadCloser: resp.Body, done: func(n int64, rerr error) {
		took := time.Since(start)
		level := slog.LevelInfo
		if resp.StatusCode >= 400 || rerr != nil || took >= SlowCall {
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
