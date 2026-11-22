// Package fakes runs local HTTP servers that stand in for outside providers
// (TMDB, OpenSubtitles) by replaying recorded responses, so every test runs
// offline.
//
// # Fixtures
//
// Each provider has a directory testdata/recorded/<provider>/ with one JSON
// file per response:
//
//	{
//	  "note": "free text: where this came from",
//	  "request": {
//	    "method": "GET",
//	    "path": "/3/search/movie",
//	    "query": {"query": "Heat", "year": "1995"},  // optional; must all match
//	    "json":  {"file_id": 101}                    // optional; JSON body keys that must match
//	  },
//	  "public": false,                               // true: no API key needed (file hosts)
//	  "response": {
//	    "status": 200,                               // default 200
//	    "headers": {"X-RateLimit-Remaining": "39"},
//	    "body": { ... },                             // JSON, or:
//	    "body_file": "files/poster.jpg"              // relative to the fixture file
//	  }
//	}
//
// "{{BASE_URL}}" anywhere in a JSON body is replaced by the server's URL, so
// responses can link back to the fake (image and download hosts). A request
// matches a fixture when method and path are equal and every listed query
// parameter and JSON key matches; the fixture with the most conditions wins.
// Unmatched requests get the provider's 404 and fail the test unless
// AllowUnmatched is called, so a missing fixture is never silent.
//
// To add a provider: a directory under testdata/recorded and a constructor
// like TMDB below that says how it authenticates.
package fakes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

// Provider describes how one fake provider behaves.
type Provider struct {
	// Name is the directory under testdata/recorded.
	Name string
	// Authorized reports whether a request carries valid credentials.
	Authorized func(r *http.Request) bool
	// Unauthorized and NotFound are the provider's own error responses.
	Unauthorized Response
	NotFound     Response
}

// Response is a canned HTTP response.
type Response struct {
	Status   int               `json:"status"`
	Headers  map[string]string `json:"headers"`
	Body     json.RawMessage   `json:"body"`
	BodyFile string            `json:"body_file"`
}

type fixture struct {
	file    string
	dir     string
	Note    string `json:"note"`
	Public  bool   `json:"public"`
	Request struct {
		Method string            `json:"method"`
		Path   string            `json:"path"`
		Query  map[string]string `json:"query"`
		JSON   map[string]any    `json:"json"`
	} `json:"request"`
	Response Response `json:"response"`
}

func (f *fixture) conditions() int { return len(f.Request.Query) + len(f.Request.JSON) }

// Request is one request the fake received.
type Request struct {
	Method  string
	Path    string
	Query   url.Values
	Header  http.Header
	Body    []byte
	Fixture string // matching fixture file name, "" if handled by an override or unmatched
}

// Server is a running fake provider.
type Server struct {
	t        testing.TB
	provider Provider
	fixtures []*fixture
	srv      *httptest.Server

	mu             sync.Mutex
	overrides      map[string]http.HandlerFunc
	requests       []Request
	unmatched      []string
	allowUnmatched bool
}

// New starts a fake for p, loading its fixtures. It stops when the test ends.
func New(t testing.TB, p Provider) *Server {
	t.Helper()
	dir := testkit.Testdata(t, "recorded", p.Name)
	fixtures, err := load(dir)
	if err != nil {
		t.Fatalf("fakes: %s: %v", p.Name, err)
	}
	s := &Server{t: t, provider: p, fixtures: fixtures, overrides: map[string]http.HandlerFunc{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(func() {
		s.srv.Close()
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.allowUnmatched && len(s.unmatched) > 0 {
			t.Errorf("fakes: %s got requests no fixture matches (add one under testdata/recorded/%s):\n  %s",
				p.Name, p.Name, strings.Join(s.unmatched, "\n  "))
		}
	})
	return s
}

// URL is the base URL to configure the provider with.
func (s *Server) URL() string { return s.srv.URL }

// Handle overrides one method and path with h, ahead of any fixture. Use it
// for behaviour fixtures cannot express: errors, quotas, slow responses.
func (s *Server) Handle(method, path string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.overrides[method+" "+path] = h
}

// AllowUnmatched stops unmatched requests from failing the test.
func (s *Server) AllowUnmatched() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allowUnmatched = true
}

// Requests returns every request received so far, in order.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	rec := Request{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone(), Body: body}

	s.mu.Lock()
	override := s.overrides[r.Method+" "+r.URL.Path]
	s.mu.Unlock()
	if override != nil {
		s.record(rec)
		r.Body = io.NopCloser(bytes.NewReader(body))
		override(w, r)
		return
	}

	f := s.match(r, body)
	if f == nil {
		s.record(rec)
		s.mu.Lock()
		s.unmatched = append(s.unmatched, fmt.Sprintf("%s %s %s", r.Method, r.URL.Path, string(body)))
		if q := r.URL.Query(); len(q) > 0 {
			s.unmatched[len(s.unmatched)-1] = fmt.Sprintf("%s %s?%s %s", r.Method, r.URL.Path, redact(q).Encode(), string(body))
		}
		s.mu.Unlock()
		s.write(w, s.provider.NotFound, "")
		return
	}
	rec.Fixture = filepath.Base(f.file)
	s.record(rec)
	if !f.Public && s.provider.Authorized != nil && !s.provider.Authorized(r) {
		s.write(w, s.provider.Unauthorized, "")
		return
	}
	s.write(w, f.Response, f.dir)
}

func (s *Server) record(r Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r)
}

// match returns the most specific fixture for r, or nil.
func (s *Server) match(r *http.Request, body []byte) *fixture {
	q := r.URL.Query()
	var reqJSON map[string]any
	if len(body) > 0 {
		_ = json.Unmarshal(body, &reqJSON) // non-JSON bodies just don't match JSON conditions
	}
	var best *fixture
	for _, f := range s.fixtures {
		if f.Request.Method != r.Method || f.Request.Path != r.URL.Path {
			continue
		}
		if !queryMatches(f.Request.Query, q) || !jsonMatches(f.Request.JSON, reqJSON) {
			continue
		}
		if best == nil || f.conditions() > best.conditions() {
			best = f
		}
	}
	return best
}

func queryMatches(want map[string]string, got url.Values) bool {
	for k, v := range want {
		if got.Get(k) != v {
			return false
		}
	}
	return true
}

func jsonMatches(want, got map[string]any) bool {
	for k, v := range want {
		if !reflect.DeepEqual(got[k], v) {
			return false
		}
	}
	return true
}

func (s *Server) write(w http.ResponseWriter, resp Response, dir string) {
	var body []byte
	switch {
	case resp.BodyFile != "":
		data, err := os.ReadFile(filepath.Join(dir, resp.BodyFile))
		if err != nil {
			s.t.Errorf("fakes: %s: %v", s.provider.Name, err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		body = data
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", contentType(resp.BodyFile, data))
		}
	case len(resp.Body) > 0:
		body = bytes.ReplaceAll(resp.Body, []byte("{{BASE_URL}}"), []byte(s.srv.URL))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	for k, v := range resp.Headers {
		w.Header().Set(k, v)
	}
	status := resp.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func contentType(name string, data []byte) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".srt", ".vtt", ".ass":
		return "text/plain; charset=utf-8"
	case ".json":
		return "application/json"
	}
	return http.DetectContentType(data)
}

// redact hides credentials in logged query strings.
func redact(q url.Values) url.Values {
	out := url.Values{}
	for k, v := range q {
		if k == "api_key" {
			v = []string{"REDACTED"}
		}
		out[k] = v
	}
	return out
}

// load reads every *.json fixture in dir (recursively) and rejects duplicates.
func load(dir string) ([]*fixture, error) {
	var fixtures []*fixture
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".json" {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		f := &fixture{file: p, dir: filepath.Dir(p)}
		if err := dec.Decode(f); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if f.Request.Method == "" || !strings.HasPrefix(f.Request.Path, "/") {
			return fmt.Errorf("%s: request.method and an absolute request.path are required", p)
		}
		if len(f.Response.Body) > 0 && f.Response.BodyFile != "" {
			return fmt.Errorf("%s: response has both body and body_file", p)
		}
		if len(f.Response.Body) > 0 {
			var compact bytes.Buffer
			if err := json.Compact(&compact, f.Response.Body); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			f.Response.Body = compact.Bytes()
		}
		fixtures = append(fixtures, f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]string{}
	for _, f := range fixtures {
		key := f.key()
		if other, ok := seen[key]; ok {
			return nil, fmt.Errorf("%s and %s match the same requests", filepath.Base(other), filepath.Base(f.file))
		}
		seen[key] = f.file
	}
	return fixtures, nil
}

func (f *fixture) key() string {
	var parts []string
	for k, v := range f.Request.Query {
		parts = append(parts, "q:"+k+"="+v)
	}
	for k, v := range f.Request.JSON {
		b, _ := json.Marshal(v)
		parts = append(parts, "j:"+k+"="+string(b))
	}
	sort.Strings(parts)
	return f.Request.Method + " " + f.Request.Path + " " + strings.Join(parts, "&")
}
