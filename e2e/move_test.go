package e2e

import (
	"bytes"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

// TestRootMoves: a whole root, with a finished library, people's state and
// a job half way through ingest, moved somewhere else keeps working, and
// no file in it names the old place.
func TestRootMoves(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.step(0, "scan")
	e.runSteps("place")
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	// Heat: stopped after encode.
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("encode")

	// People's state.
	s := e.serve()
	dana := s.newProfile("Dana")
	const ep = "tt0903747-s01e04"
	for path, body := range map[string]any{
		"/api/progress/" + ep:            map[string]int64{"position_ms": 700, "duration_ms": 2000},
		"/api/subtitles/" + ep + "/sync": map[string]any{"file": "subs/he.embedded-1.vtt", "anchors": []map[string]any{{"at_ms": 0, "offset_ms": 300, "mode": "hold"}}},
	} {
		if code := s.do(http.MethodPut, path, dana, body, nil); code != http.StatusOK {
			t.Fatalf("PUT %s: %d", path, code)
		}
	}
	s.stop()

	// Move it.
	old := e.Root
	e.Root = filepath.Join(t.TempDir(), "elsewhere", "kino")
	if err := os.MkdirAll(filepath.Dir(e.Root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(old, e.Root); err != nil {
		t.Fatal(err)
	}

	// Ingest goes on from where it stopped.
	e.runSteps("place")
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build after the move: %s%s", r.Stdout, r.Stderr)
	}

	// Everything serves, and people's state is still there.
	s = e.serve()
	var v struct {
		Progress *struct {
			PositionMS int64 `json:"position_ms"`
		} `json:"progress"`
		Subtitles []struct {
			File string `json:"file"`
			URL  string `json:"url"`
			Sync []struct {
				OffsetMS int64 `json:"offset_ms"`
			} `json:"sync"`
		} `json:"subtitles"`
	}
	s.get("/api/videos/"+ep, dana, http.StatusOK, &v)
	if v.Progress == nil || v.Progress.PositionMS != 700 {
		t.Errorf("progress after the move: %+v", v.Progress)
	}
	synced := false
	for _, sub := range v.Subtitles {
		if sub.File == "subs/he.embedded-1.vtt" && len(sub.Sync) == 1 && sub.Sync[0].OffsetMS == 300 {
			synced = true
		}
		if resp, _ := fetch(t, s.URL+sub.URL, nil); resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s: %d", sub.URL, resp.StatusCode)
		}
	}
	if !synced {
		t.Errorf("sync map lost: %+v", v.Subtitles)
	}
	for _, p := range []string{"/media/" + ep + "/video", "/media/tt0113277/video", "/img/title/tt0113277/poster-200.jpg",
		"/img/person/nm0000134/photo-200.jpg", "/api/titles/tt0113277"} {
		profile := map[string]string{"X-Profile": "1"}
		if resp, _ := fetch(t, s.URL+p, profile); resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s after the move: %d", p, resp.StatusCode)
		}
	}

	if _, err := os.Stat(filepath.Join(e.Root, "library", "movies", "heat-1995-tt0113277", "meta.json")); err != nil {
		t.Errorf("the half-done job was not finished after the move: %v", err)
	}

	// No file names the old root (logs aside: they record what happened).
	err := filepath.WalkDir(e.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(e.Root, p)
		if strings.HasPrefix(rel, "logs"+string(filepath.Separator)) {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte(old)) {
			t.Errorf("%s names the old root", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
