package fakes

import (
	"encoding/json"
	"net/http"
	"testing"
)

// Credentials the fakes accept. Configure providers with these in tests.
const (
	TMDBAPIKey          = "fake-tmdb-key"
	OpenSubtitlesAPIKey = "fake-opensubtitles-key"
)

// TMDB starts a fake TMDB API v3. It accepts the api_key query parameter or
// a bearer token equal to TMDBAPIKey, and also serves images under /t/p/.
func TMDB(t testing.TB) *Server {
	t.Helper()
	return New(t, Provider{
		Name: "tmdb",
		Authorized: func(r *http.Request) bool {
			return r.URL.Query().Get("api_key") == TMDBAPIKey ||
				r.Header.Get("Authorization") == "Bearer "+TMDBAPIKey
		},
		Unauthorized: Response{Status: http.StatusUnauthorized, Body: mustJSON(map[string]any{
			"success": false, "status_code": 7, "status_message": "Invalid API key: You must be granted a valid key.",
		})},
		NotFound: Response{Status: http.StatusNotFound, Body: mustJSON(map[string]any{
			"success": false, "status_code": 34, "status_message": "The resource you requested could not be found.",
		})},
	})
}

// OpenSubtitles starts a fake OpenSubtitles REST API (v1). It requires the
// Api-Key header to equal OpenSubtitlesAPIKey; downloaded files are served
// publicly under /files/. Per-account quotas are added with Handle in the
// tests that need them.
func OpenSubtitles(t testing.TB) *Server {
	t.Helper()
	return New(t, Provider{
		Name: "opensubtitles",
		Authorized: func(r *http.Request) bool {
			return r.Header.Get("Api-Key") == OpenSubtitlesAPIKey
		},
		Unauthorized: Response{Status: http.StatusForbidden, Body: mustJSON(map[string]any{
			"message": "You cannot consume this service", "status": 403,
		})},
		NotFound: Response{Status: http.StatusNotFound, Body: mustJSON(map[string]any{
			"message": "Not found", "status": 404,
		})},
	})
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// Wikidata starts a fake of Wikidata's query service: a recorded answer
// per curated list's query, no key.
func Wikidata(t testing.TB) *Server {
	t.Helper()
	return New(t, Provider{
		Name:       "wikidata",
		Authorized: func(*http.Request) bool { return true },
		NotFound:   Response{Status: http.StatusNotFound},
	})
}

// IMDb starts a fake of IMDb's datasets host: gzipped TSV files, no key.
func IMDb(t testing.TB) *Server {
	t.Helper()
	return New(t, Provider{
		Name:       "imdb",
		Authorized: func(*http.Request) bool { return true },
		NotFound:   Response{Status: http.StatusNotFound},
	})
}
