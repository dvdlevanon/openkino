package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeConfig writes openkino.yaml into root.
func writeConfig(t *testing.T, root, yaml string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "openkino.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConfigFoundFromSubdirectory(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, "languages: {subtitles: [he, en]}\nprovider_settings: {tmdb: {api_key: s3cret}}\n")
	sub := filepath.Join(root, "library", "movies")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	r := openkino(t, sub, "config", "--json")
	if r.Code != 0 {
		t.Fatalf("exit %d: %s", r.Code, r.Stderr)
	}
	var got struct {
		Root   string `json:"root"`
		Config struct {
			Languages struct {
				DefaultSubtitles string `json:"default_subtitles"`
			} `json:"languages"`
			Port int `json:"port"`
		} `json:"config"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &got); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, r.Stdout)
	}
	if got.Root != root || got.Config.Languages.DefaultSubtitles != "he" || got.Config.Port != 8080 {
		t.Errorf("got %+v", got)
	}
	if strings.Contains(r.Stdout, "s3cret") {
		t.Errorf("secret printed: %s", r.Stdout)
	}
}

func TestBadConfigFailsClearly(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want []string
	}{
		{"three-letter language", "languages: {subtitles: [heb]}\n", []string{`"heb" is not an ISO 639-1 language code (did you mean "he"?)`}},
		{"typo in key", "languages: {subtitles: [he]}\nprot: 80\n", []string{`line 2: unknown key "prot"`}},
		{"unknown provider", "languages: {subtitles: [he]}\nproviders: {metadata: [imdb-scraper, tmdb], subtitles: [tmdb]}\n", []string{
			"2 problems",
			`providers.metadata[0]: unknown provider "imdb-scraper" (this build has: imdb, opensubtitles, tmdb, wikidata)`,
			`providers.subtitles[0]: "tmdb" has no subtitles (it has: metadata, artwork, people)`,
		}},
		{"several problems", "languages: {subtitles: [he], default_subtitles: en}\nport: 0\n", []string{"2 problems", "port: 0 is out of range", `languages.default_subtitles: "en" must be one of`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeConfig(t, root, tt.yaml)
			r := openkino(t, root, "config")
			if r.Code != 1 {
				t.Errorf("exit %d, want 1", r.Code)
			}
			if !strings.Contains(r.Stderr, filepath.Join(root, "openkino.yaml")) {
				t.Errorf("stderr does not name the file: %s", r.Stderr)
			}
			for _, w := range tt.want {
				if !strings.Contains(r.Stderr, w) {
					t.Errorf("stderr %q\ndoes not contain %q", r.Stderr, w)
				}
			}
		})
	}
}

func TestNoConfigSuggestsInit(t *testing.T) {
	r := openkino(t, t.TempDir(), "config")
	if r.Code != 1 || !strings.Contains(r.Stderr, `run "openkino init"`) {
		t.Errorf("exit %d, stderr %s", r.Code, r.Stderr)
	}
}
