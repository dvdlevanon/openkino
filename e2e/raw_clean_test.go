package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

// writeRaw writes a small file into raw/.
func (e *env) writeRaw(rel, content string) {
	e.t.Helper()
	p := e.Path("raw", rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// TestPlaceCleansRaw: once a release folder holds nothing left to ingest,
// place sends all of it (screenshots, notes, samples) to the trash; a
// folder with a file still downloading stays. Subtitles in a "Subtitles"
// folder come with the video.
func TestPlaceCleansRaw(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	srt, err := os.ReadFile(testkit.Testdata(t, "subs", "en.utf8-bom-crlf.srt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(e.Path("raw", "Heat (1995)", heatRelease+".en.srt")); err != nil {
		t.Fatal(err)
	}
	e.writeRaw("Heat (1995)/Subtitles/Heat English.srt", string(srt))
	e.writeRaw("Heat (1995)/screenshot_1.jpg", "not really a jpeg")
	e.writeRaw("Heat (1995)/Torrent Downloaded From Somewhere.txt", "hello")
	// A big archive is the release's clutter too, once the video is placed.
	e.writeRaw("Heat (1995)/heat.tar.gz", "")
	if err := os.Truncate(e.Path("raw", "Heat (1995)", "heat.tar.gz"), 600<<20); err != nil { // sparse
		t.Fatal(err)
	}
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.writeRaw("Breaking Bad/Season 01/Breaking.Bad.S01E05.720p.BluRay.x264-DEMAND.mkv.part", "half a download")
	e.writeRaw("Breaking Bad/info.txt", "hello")
	e.step(0, "scan")
	e.runSteps("place")

	// Heat: the subtitle from Subtitles/ is a candidate; its folder is gone, all of it in the trash.
	m, err := meta.LoadAs[*meta.Movie](e.Path("library", "movies", "heat-1995-tt0113277", "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	loose := 0
	for _, s := range m.Video.Subtitles {
		if s.Source == meta.SourceLoose && s.Language == "en" {
			loose++
		}
	}
	if loose != 1 {
		t.Errorf("the subtitle in Subtitles/ was not used: %+v", m.Video.Subtitles)
	}
	if e.Exists("raw", "Heat (1995)") {
		t.Error("Heat's folder is still in raw/")
	}
	for _, f := range []string{"screenshot_1.jpg", "Torrent Downloaded From Somewhere.txt", "heat.tar.gz", "Sample/heat-sample.mkv"} {
		if got, _ := filepath.Glob(e.Path("trash", "*", "raw", "Heat (1995)", f)); len(got) != 1 {
			t.Errorf("%s is not in the trash", f)
		}
	}

	// Breaking Bad: S01E05 is still downloading, so the folder stays.
	if !e.Exists("raw", "Breaking Bad", "Season 01", "Breaking.Bad.S01E05.720p.BluRay.x264-DEMAND.mkv.part") || !e.Exists("raw", "Breaking Bad", "info.txt") {
		t.Error("a folder with a download in progress was cleaned")
	}
	if e.Exists("raw", "Breaking Bad", "Season 01", "Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv") {
		t.Error("S01E04's source is still in raw/")
	}
	if r := e.Run("check"); strings.Contains(r.Stdout, "raw/") {
		t.Errorf("check: %s", r.Stdout)
	}
}
