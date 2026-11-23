package fakes

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func get(t *testing.T, url string, header map[string]string) (int, http.Header, []byte) {
	t.Helper()
	return do(t, http.MethodGet, url, header, "")
}

func do(t *testing.T, method, url string, header map[string]string, body string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, b
}

func TestTMDB(t *testing.T) {
	s := TMDB(t)
	key := "api_key=" + TMDBAPIKey

	t.Run("most specific fixture wins", func(t *testing.T) {
		_, _, body := get(t, s.URL()+"/3/search/movie?query=Heat&year=1995&"+key, nil)
		var r struct {
			TotalResults int `json:"total_results"`
		}
		if err := json.Unmarshal(body, &r); err != nil || r.TotalResults != 1 {
			t.Errorf("with year: %s", body)
		}
		_, _, body = get(t, s.URL()+"/3/search/movie?query=Heat&"+key, nil)
		if err := json.Unmarshal(body, &r); err != nil || r.TotalResults != 2 {
			t.Errorf("without year: %s", body)
		}
	})

	t.Run("bearer token works too", func(t *testing.T) {
		code, _, _ := get(t, s.URL()+"/3/movie/949?append_to_response=credits,external_ids,translations", map[string]string{"Authorization": "Bearer " + TMDBAPIKey})
		if code != http.StatusOK {
			t.Errorf("code %d", code)
		}
	})

	t.Run("wrong key", func(t *testing.T) {
		code, _, body := get(t, s.URL()+"/3/configuration?api_key=nope", nil)
		if code != http.StatusUnauthorized || !strings.Contains(string(body), `"status_code":7`) {
			t.Errorf("code %d: %s", code, body)
		}
	})

	t.Run("base URL is substituted", func(t *testing.T) {
		_, _, body := get(t, s.URL()+"/3/configuration?"+key, nil)
		if !strings.Contains(string(body), `"secure_base_url":"`+s.URL()+`/t/p/"`) {
			t.Errorf("body: %s", body)
		}
	})

	t.Run("images need no key", func(t *testing.T) {
		code, h, body := get(t, s.URL()+"/t/p/original/heat-poster.jpg", nil)
		want, _ := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "recorded", "tmdb", "files", "heat-poster.jpg"))
		if code != http.StatusOK || h.Get("Content-Type") != "image/jpeg" || string(body) != string(want) {
			t.Errorf("code %d, type %s, %d bytes", code, h.Get("Content-Type"), len(body))
		}
	})

	reqs := s.Requests()
	if len(reqs) != 6 || reqs[0].Fixture != "search-movie-heat-1995.json" || reqs[1].Fixture != "search-movie-heat.json" {
		t.Errorf("requests: %+v", reqs)
	}
}

func TestOpenSubtitles(t *testing.T) {
	s := OpenSubtitles(t)
	h := map[string]string{"Api-Key": OpenSubtitlesAPIKey, "Content-Type": "application/json"}

	code, _, body := do(t, http.MethodPost, s.URL()+"/api/v1/download", h, `{"file_id": 102}`)
	var d struct{ Link string }
	if err := json.Unmarshal(body, &d); err != nil || code != http.StatusOK || d.Link != s.URL()+"/files/102.srt" {
		t.Fatalf("download: %d %s", code, body)
	}
	code, _, file := get(t, d.Link, nil)
	if code != http.StatusOK || !strings.Contains(string(file), "00:00:00,200 --> 00:00:00,900") {
		t.Errorf("file: %d %q", code, file)
	}

	code, _, _ = do(t, http.MethodPost, s.URL()+"/api/v1/download", map[string]string{"Api-Key": "nope"}, `{"file_id": 101}`)
	if code != http.StatusForbidden {
		t.Errorf("bad key: %d", code)
	}
}

func TestOverrideAndUnmatched(t *testing.T) {
	s := OpenSubtitles(t)
	s.Handle(http.MethodPost, "/api/v1/download", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotAcceptable)
		_, _ = io.WriteString(w, `{"message":"You have downloaded your allowed 20 subtitles for 24h"}`)
	})
	code, _, _ := do(t, http.MethodPost, s.URL()+"/api/v1/download", map[string]string{"Api-Key": OpenSubtitlesAPIKey}, `{"file_id": 101}`)
	if code != http.StatusNotAcceptable {
		t.Errorf("override: %d", code)
	}

	s.AllowUnmatched()
	code, _, body := do(t, http.MethodPost, s.URL()+"/api/v1/download", nil, "")
	if code != http.StatusNotAcceptable {
		t.Errorf("override applies regardless of body: %d %s", code, body)
	}
	code, _, _ = get(t, s.URL()+"/api/v1/nothing-here", nil)
	if code != http.StatusNotFound {
		t.Errorf("unmatched: %d", code)
	}
}

// TestUnmatchedFailsTheTest runs a fake under a fake testing.TB to check that
// an unmatched request is reported when the test ends.
func TestUnmatchedFailsTheTest(t *testing.T) {
	ft := &fakeT{TB: t}
	s := TMDB(ft)
	get(t, s.URL()+"/3/movie/1?api_key="+TMDBAPIKey, nil)
	ft.cleanup()
	if !strings.Contains(ft.errors, "GET /3/movie/1?api_key=REDACTED") {
		t.Errorf("errors: %q", ft.errors)
	}
}

func TestLoadRejectsBadFixtures(t *testing.T) {
	write := func(dir, name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"unknown field", map[string]string{"a.json": `{"request": {"method": "GET", "path": "/x"}, "respnse": {}}`}, "unknown field"},
		{"no path", map[string]string{"a.json": `{"request": {"method": "GET"}}`}, "absolute request.path"},
		{"both bodies", map[string]string{"a.json": `{"request": {"method": "GET", "path": "/x"}, "response": {"body": {}, "body_file": "f"}}`}, "both body and body_file"},
		{"duplicates", map[string]string{
			"a.json": `{"request": {"method": "GET", "path": "/x", "query": {"q": "1"}}}`,
			"b.json": `{"request": {"method": "GET", "path": "/x", "query": {"q": "1"}}}`,
		}, "a.json and b.json match the same requests"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for n, b := range tt.files {
				write(dir, n, b)
			}
			if _, err := load(dir); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("load: %v", err)
			}
		})
	}
}

type fakeT struct {
	testing.TB
	errors   string
	cleanups []func()
}

func (f *fakeT) Errorf(format string, args ...any) { f.errors += fmt.Sprintf(format, args...) }
func (f *fakeT) Cleanup(fn func())                 { f.cleanups = append(f.cleanups, fn) }
func (f *fakeT) cleanup() {
	for _, fn := range slices.Backward(f.cleanups) {
		fn()
	}
}
