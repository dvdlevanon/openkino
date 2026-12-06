package e2e

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
	"github.com/dvdlevanon/openkino/internal/testkit/fakes"
)

// env is one end-to-end scenario: an initialised drive root whose config
// points every provider at a local fake.
type env struct {
	t    *testing.T
	Root string
	TMDB *fakes.Server
	Subs *fakes.Server
	IMDb *fakes.Server
	Wiki *fakes.Server
	// ListsURL and CuratedURL are where the config sends the IMDb and
	// Wikidata providers: a server that has nothing, or their fakes
	// (useLists).
	ListsURL, CuratedURL string
}

// useWiki points the Wikidata provider (curated lists, trivia) and
// Wikipedia at their fakes.
func (e *env) useWiki() {
	e.CuratedURL = e.Wiki.URL()
	e.WriteConfig(e.Config())
}

// useLists points the IMDb and Wikidata providers at their fakes, so
// shelves makes the outside lists.
func (e *env) useLists() {
	e.ListsURL, e.CuratedURL = e.IMDb.URL(), e.Wiki.URL()
	e.WriteConfig(e.Config())
}

// newEnv starts the fakes, runs `openkino init` on a fresh root and writes a
// config that uses the fakes with Hebrew and English subtitles.
func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{
		t:    t,
		Root: filepath.Join(t.TempDir(), "kino"),
		TMDB: fakes.TMDB(t),
		Subs: fakes.OpenSubtitles(t),
		IMDb: fakes.IMDb(t),
		Wiki: fakes.Wikidata(t),
	}
	// Outside lists stay out of the way (404) unless a test asks for them
	// (useLists): every ingest.sh runs shelves.
	none := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(none.Close)
	e.ListsURL, e.CuratedURL = none.URL, none.URL
	if r := openkino(t, t.TempDir(), "init", e.Root); r.Code != 0 {
		t.Fatalf("init: exit %d: %s", r.Code, r.Stderr)
	}
	e.WriteConfig(e.Config())
	return e
}

// Config returns the scenario's default openkino.yaml.
func (e *env) Config() string {
	return fmt.Sprintf(`languages:
  subtitles: [he, en]
  metadata: [en]
encode: {crf: 50, preset: 12}
provider_settings:
  tmdb:
    api_key: %s
    base_url: %s
  opensubtitles:
    base_url: %s
    accounts:
      - {api_key: %s, username: user1, password: pass1, daily_limit: 20}
  imdb:
    base_url: %s
  wikidata:
    base_url: %s
    api_url: %s
    wikipedia_url: %s/wikipedia/{lang}
`, fakes.TMDBAPIKey, e.TMDB.URL(), e.Subs.URL(), fakes.OpenSubtitlesAPIKey, e.ListsURL, e.CuratedURL, e.CuratedURL, e.CuratedURL)
}

// WriteConfig replaces the root's openkino.yaml.
func (e *env) WriteConfig(yaml string) {
	e.t.Helper()
	writeConfig(e.t, e.Root, yaml)
}

// Run runs openkino in the root.
func (e *env) Run(args ...string) result {
	e.t.Helper()
	return openkino(e.t, e.Root, args...)
}

// Answer runs openkino in the root, answering its questions with stdin.
func (e *env) Answer(stdin string, args ...string) result {
	e.t.Helper()
	return openkinoWith(e.t, e.Root, stdin, true, args...)
}

// Path joins elements onto the root.
func (e *env) Path(elem ...string) string {
	return filepath.Join(append([]string{e.Root}, elem...)...)
}

// AddRaw copies a file into raw/ under rel (e.g. "Heat (1995)/Heat.1995.1080p.mkv")
// and returns its path.
func (e *env) AddRaw(src, rel string) string {
	e.t.Helper()
	return testkit.Copy(e.t, src, e.Path("raw", rel))
}

// Exists reports whether a path under the root exists.
func (e *env) Exists(elem ...string) bool {
	_, err := os.Stat(e.Path(elem...))
	return err == nil
}
