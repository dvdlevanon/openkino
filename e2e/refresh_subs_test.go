package e2e

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFindMoreRemovesOtherTitles: searching a title's subtitles again
// removes the OpenSubtitles candidates the search no longer finds for it
// (an older search took them from another film with an alike name),
// except one someone chose; the rest stay.
func TestFindMoreRemovesOtherTitles(t *testing.T) {
	e := libraryEnv(t)
	dir := e.Path("library", "movies", "heat-1995-tt0113277")
	metaPath := filepath.Join(dir, "meta.json")
	var doc map[string]any
	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	video := doc["video"].(map[string]any)
	subs := video["subtitles"].([]any)
	vtt := []byte("WEBVTT\n\n00:00:00.200 --> 00:00:00.900\nBlack Butterfly\n")
	for _, id := range []string{"998", "999"} { // two from another film; 998 gets chosen
		file := "subs/he.opensubtitles-" + id + ".vtt"
		if err := os.WriteFile(filepath.Join(dir, file), vtt, 0o644); err != nil {
			t.Fatal(err)
		}
		subs = append(subs, map[string]any{"file": file, "language": "he", "source": "opensubtitles", "source_id": id,
			"release_name": "Black.Butterfly.2017.1080p.WEB-DL.DD5.H264-FGT", "fps": 25, "score": 0.24, "reason": "release 23% alike"})
	}
	video["subtitles"] = subs
	out, _ := json.MarshalIndent(doc, "", "  ")
	if err := os.WriteFile(metaPath, append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}

	s := e.serve()
	if code := s.do(http.MethodPut, "/api/subtitles/tt0113277/choice", guest, map[string]string{"language": "he", "file": "subs/he.opensubtitles-998.vtt"}, nil); code != http.StatusOK {
		t.Fatalf("choose 998: %d", code)
	}
	var res struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}
	if code := s.do(http.MethodPost, "/api/subtitles/tt0113277/requests", guest, map[string]string{"language": "he"}, &res); code != http.StatusOK ||
		!strings.Contains(res.Message, "removed 1 that were not for this title") {
		t.Fatalf("search again: %d %+v\n%s", code, res, s.log())
	}

	var v struct {
		Subtitles []struct {
			File string `json:"file"`
		} `json:"subtitles"`
	}
	s.get("/api/videos/tt0113277", guest, http.StatusOK, &v)
	files := map[string]bool{}
	for _, sub := range v.Subtitles {
		files[sub.File] = true
	}
	if files["subs/he.opensubtitles-999.vtt"] || !files["subs/he.opensubtitles-998.vtt"] || !files["subs/he.opensubtitles-102.vtt"] {
		t.Errorf("after searching again: %v", files)
	}
	if _, err := os.Stat(filepath.Join(dir, "subs", "he.opensubtitles-999.vtt")); !os.IsNotExist(err) {
		t.Errorf("999 still in the library: %v", err)
	}
	trashed, _ := filepath.Glob(e.Path("trash", "*", "library", "movies", "heat-1995-tt0113277", "subs", "he.opensubtitles-999.vtt"))
	if len(trashed) != 1 {
		t.Errorf("999 not in trash/: %v", trashed)
	}
}
