package logx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	when := time.Date(2026, 11, 25, 14, 3, 7, 123_000_000, time.UTC)
	tests := []struct {
		name  string
		color bool
		log   func(*slog.Logger)
		want  string
	}{
		{"columns", false, func(l *slog.Logger) {
			Component(l, "http").Info("GET /api/home", "status", 200, "took", 12*time.Millisecond)
		}, "2026-11-25 14:03:07.123 INFO  http     GET /api/home status=200 took=12ms\n"},
		{"no component", false, func(l *slog.Logger) { l.Warn("hello") },
			"2026-11-25 14:03:07.123 WARN  -        hello\n"},
		{"component as an attribute", false, func(l *slog.Logger) { l.Error("x", "component", "db", "err", errors.New("disk full")) },
			"2026-11-25 14:03:07.123 ERROR db       x err=\"disk full\"\n"},
		{"debug", false, func(l *slog.Logger) { l.Debug("d") }, "2026-11-25 14:03:07.123 DEBUG -        d\n"},
		{"quoting and groups", false, func(l *slog.Logger) {
			l.WithGroup("req").Info("m", "q", "a b", "e", "", "n", 1.5, slog.Group("g", "k", "v"))
		}, "2026-11-25 14:03:07.123 INFO  -        m req.q=\"a b\" req.e=\"\" req.n=1.5 req.g.k=v\n"},
		{"a message on one line", false, func(l *slog.Logger) { l.Info("two\nlines") },
			"2026-11-25 14:03:07.123 INFO  -        two lines\n"},
		{"color", true, func(l *slog.Logger) { Component(l, "db").Warn("slow query") },
			"2026-11-25 14:03:07.123 \x1b[33mWARN \x1b[0m \x1b[2mdb      \x1b[0m slow query\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			h := NewHandler(&b, Options{Level: slog.LevelDebug, Color: tt.color})
			tt.log(slog.New(fixedTime{h, when}))
			if b.String() != tt.want {
				t.Errorf("got  %q\nwant %q", b.String(), tt.want)
			}
		})
	}
}

// fixedTime gives every record the same time.
type fixedTime struct {
	slog.Handler
	t time.Time
}

func (f fixedTime) Handle(ctx context.Context, r slog.Record) error {
	r.Time = f.t
	return f.Handler.Handle(ctx, r)
}
func (f fixedTime) WithAttrs(as []slog.Attr) slog.Handler {
	return fixedTime{f.Handler.WithAttrs(as), f.t}
}
func (f fixedTime) WithGroup(n string) slog.Handler { return fixedTime{f.Handler.WithGroup(n), f.t} }

func TestLevel(t *testing.T) {
	var b bytes.Buffer
	l := slog.New(NewHandler(&b, Options{Level: slog.LevelWarn}))
	l.Info("hidden")
	l.Warn("shown")
	if strings.Contains(b.String(), "hidden") || !strings.Contains(b.String(), "shown") {
		t.Errorf("%q", b.String())
	}
	for s, want := range map[string]slog.Level{"debug": slog.LevelDebug, "INFO": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError, "": slog.LevelWarn, "x": slog.LevelWarn} {
		if got := ParseLevel(s, slog.LevelWarn); got != want {
			t.Errorf("ParseLevel(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestDurationSize(t *testing.T) {
	for d, want := range map[time.Duration]string{
		850 * time.Microsecond: "850µs", 12345 * time.Microsecond: "12ms", 1440 * time.Millisecond: "1.4s", 123 * time.Second: "2m3s",
	} {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%v) = %s, want %s", d, got, want)
		}
	}
	for n, want := range map[int64]string{512: "512B", 3482: "3.4KB", 12 << 20: "12.0MB", 1288490189: "1.2GB"} {
		if got := Size(n); got != want {
			t.Errorf("Size(%d) = %s, want %s", n, got, want)
		}
	}
}

func TestRedactURL(t *testing.T) {
	u, _ := url.Parse("https://user:pw@api.example.org/3/search/movie?api_key=SECRET&query=Heat+1995&token=T")
	got := RedactURL(u)
	if strings.Contains(got, "SECRET") || strings.Contains(got, "pw") || strings.Contains(got, "=T") || !strings.Contains(got, "query=Heat+1995") {
		t.Errorf("RedactURL: %s", got)
	}
}

func TestTransport(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()
	var b bytes.Buffer
	c := &http.Client{Transport: Transport(nil, slog.New(NewHandler(&b, Options{})))}
	long := url.QueryEscape("SELECT ?kind WHERE { ?f wdt:P345 \"tt0113277\". " + strings.Repeat("{ ?f wdt:P31 ?v } UNION ", 20) + "}")
	for _, p := range []string{"/ok?api_key=SECRET&q=1", "/missing", "/slow?query=" + long} {
		resp, err := c.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("want one line per call:\n%s", b.String())
	}
	if !regexp.MustCompile(`INFO  -        GET http://127\.0\.0\.1:\d+/ok\?api_key=REDACTED&q=1 status=200 took=\S+ size=5B$`).MatchString(lines[0]) {
		t.Errorf("ok call: %s", lines[0])
	}
	if !strings.Contains(lines[1], "WARN ") || !strings.Contains(lines[1], "/missing status=404") {
		t.Errorf("404 call: %s", lines[1])
	}
	// A long query is shown readable and cut.
	if !strings.Contains(lines[2], `/slow?query=SELECT ?kind WHERE { ?f wdt:P345 "tt0113277".`) || !strings.Contains(lines[2], "… status=200") || len(lines[2]) > 300 {
		t.Errorf("long call: %s", lines[2])
	}
	if strings.Contains(b.String(), "SECRET") {
		t.Error("the key is in the log")
	}
}
