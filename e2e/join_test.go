package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

func workJobs(t *testing.T, e *env) []string {
	t.Helper()
	ents, err := os.ReadDir(e.Path("work"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range ents {
		if d.IsDir() && !strings.HasPrefix(d.Name(), ".") {
			out = append(out, d.Name())
		}
	}
	return out
}

// TestJoinParts: a film on two CDs is joined into one file before scan
// makes its job, the parts go to the trash, and it is identified like any
// film; a lone CD2 waits for its CD1, with no job.
func TestJoinParts(t *testing.T) {
	e := newEnv(t)
	clip := testkit.Media(t, testkit.H264AAC)
	e.AddRaw(clip, "Heat (1995)/Heat.1995.CD1.1080p.BluRay.x264-AMIABLE.mkv")
	e.AddRaw(clip, "Heat (1995)/Heat.1995.CD2.1080p.BluRay.x264-AMIABLE.mkv")
	e.AddRaw(clip, "Thief (1981)/Thief.1981.CD2.mkv")
	out := e.step(0, "scan")
	var joined, waiting, made int
	for _, r := range out.Results {
		switch {
		case r.Status == "done" && strings.Contains(r.Message, "joined 2 parts"):
			joined++
		case r.Status == "skipped" && strings.Contains(r.Message, "waiting for its other parts (part 1)"):
			waiting++
		case r.Status == "done" && strings.HasPrefix(r.Message, "new job"):
			made++
		}
	}
	if joined != 1 || waiting != 1 || made != 1 {
		t.Fatalf("scan: %+v", out.Results)
	}
	if !e.Exists("raw", "Heat (1995)", "Heat.1995.1080p.BluRay.x264-AMIABLE.mkv") || e.Exists("raw", "Heat (1995)", "Heat.1995.CD1.1080p.BluRay.x264-AMIABLE.mkv") {
		t.Error("raw/ after joining: want the joined file, not the parts")
	}
	if trashed, _ := filepath.Glob(e.Path("trash", "*", "raw", "Heat (1995)", "*CD2*")); len(trashed) != 1 {
		t.Errorf("CD2 in the trash: %v", trashed)
	}
	if jobs := workJobs(t, e); len(jobs) != 1 || !strings.HasPrefix(jobs[0], "heat-1995-1080p") {
		t.Errorf("jobs: %v", jobs)
	}
	r := only(t, e.step(0, "identify"), "done")
	if !strings.Contains(r.Message, "tt0113277") {
		t.Errorf("identify: %+v", r)
	}
	// Again: nothing new; the lone CD2 still waits.
	for _, r := range e.step(0, "scan").Results {
		if r.Status == "done" {
			t.Errorf("second scan did something: %+v", r)
		}
	}
}

// TestJoinPartFromLibrary: an older openkino took CD1 alone as the film;
// when its CD2 comes, scan brings CD1 back from the library (as redo
// would) and joins them.
func TestJoinPartFromLibrary(t *testing.T) {
	e := newEnv(t)
	clip := testkit.Media(t, testkit.H264AAC)
	e.AddRaw(clip, "Heat (1995)/Heat.1995.1080p.BluRay.x264-AMIABLE.mkv")
	e.step(0, "scan")
	e.runSteps("place")
	path := e.Path("library", "movies", "heat-1995-tt0113277", "meta.json")
	m, err := meta.LoadAs[*meta.Movie](path)
	if err != nil {
		t.Fatal(err)
	}
	m.Video.Source.FileName, m.Video.Source.ReleaseName = "Heat.1995.CD1.mkv", "Heat.1995.CD1"
	if _, err := meta.Save(path, m); err != nil {
		t.Fatal(err)
	}
	e.AddRaw(clip, "Heat/Heat.1995.CD2.mkv")

	out := e.step(0, "scan")
	msgs := ""
	for _, r := range out.Results {
		msgs += r.Status + " " + r.Message + "\n"
	}
	if !strings.Contains(msgs, `held only part 1 of "Heat.1995"`) || !strings.Contains(msgs, "joined 2 parts") || !strings.Contains(msgs, "new job") {
		t.Fatalf("scan:\n%s", msgs)
	}
	if e.Exists("library", "movies", "heat-1995-tt0113277") || !e.Exists("raw", "Heat.1995.CD1", "Heat.1995.mkv") {
		t.Error("want the half film out of the library and the joined film in raw/")
	}
}
