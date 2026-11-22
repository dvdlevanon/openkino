package e2e

import (
	"encoding/json"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

// TestHarness checks the scenario environment every later e2e test builds on.
func TestHarness(t *testing.T) {
	e := newEnv(t)

	r := e.Run("config", "--json")
	if r.Code != 0 {
		t.Fatalf("config: exit %d: %s", r.Code, r.Stderr)
	}
	var got struct {
		Config struct {
			ProviderSettings map[string]map[string]any `json:"provider_settings"`
		} `json:"config"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &got); err != nil {
		t.Fatal(err)
	}
	if u := got.Config.ProviderSettings["tmdb"]["base_url"]; u != e.TMDB.URL() {
		t.Errorf("tmdb base_url = %v, want %s", u, e.TMDB.URL())
	}
	if u := got.Config.ProviderSettings["opensubtitles"]["base_url"]; u != e.Subs.URL() {
		t.Errorf("opensubtitles base_url = %v, want %s", u, e.Subs.URL())
	}

	p := e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat (1995)/Heat.1995.1080p.BluRay.x264.mkv")
	if !e.Exists("raw", "Heat (1995)", "Heat.1995.1080p.BluRay.x264.mkv") || p != e.Path("raw", "Heat (1995)", "Heat.1995.1080p.BluRay.x264.mkv") {
		t.Errorf("AddRaw: %s", p)
	}
}
