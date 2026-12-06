package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

// TestHintDoubts: an id a media server put in a folder name is checked
// against the file. A length far from the title's runtime asks; so does a
// year in the file name that something else fits better. A wrong year that
// nothing fits better is no reason to ask.
func TestHintDoubts(t *testing.T) {
	dir := "Heat (1995) [imdbid-tt0113277]/"
	for _, tt := range []struct {
		name, media, file string
		status, msg       string
	}{
		{"length", testkit.Hour, "Heat.1995.mkv", "needs-human", "Heat (1995), 170 min long, but the file is 60 min"},
		{"year fits another", testkit.H264AAC, "[1986] Heat.mkv", "needs-human", "is Heat (1995), but the file name says 1986"},
		{"year fits nothing better", testkit.H264AAC, "[1998] Heat.mkv", "done", "the file name says 1998, and nothing fits that better"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.AddRaw(testkit.Media(t, tt.media), dir+tt.file)
			only(t, e.step(0, "scan"), "done")
			want := 0
			if tt.status != "done" {
				want = 2
			}
			if r := only(t, e.step(want, "identify"), tt.status); !strings.Contains(r.Message, tt.msg) {
				t.Errorf("identify: %+v", r)
			}
		})
	}
	// Asked on a terminal: the id's title and what the file's name finds.
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), dir+"[1986] Heat.mkv")
	only(t, e.step(0, "scan"), "done")
	a := e.Answer("1\n", "identify", "--json")
	if !strings.Contains(a.Stderr, "1) Heat (1986), movie") || !strings.Contains(a.Stderr, "Heat (1995), movie") {
		t.Errorf("question:\n%s", a.Stderr)
	}
	if !strings.Contains(a.Stdout, "Heat (1986) tt") && !strings.Contains(a.Stdout, "Heat (1986) ok-") {
		t.Errorf("answer 1: %s", a.Stdout)
	}
}

// TestNotTitles: videos in a release's extras folders (Featurettes/…) and
// temporary files ("….tmp.mp4") are not titles: scan leaves them, a job an
// older scan made for one ends at identify, and they go to the trash with
// the release once its title is placed.
func TestNotTitles(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat (1995)/Featurettes/Making Of.mkv")
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat (1995)/Behind The Scenes/Shootout.mkv")
	e.AddRaw(testkit.Media(t, testkit.AV1AAC), "Heat (1995)/"+heatRelease+".tmp.mp4")
	only(t, e.step(0, "scan"), "done") // Heat itself, nothing else

	// A job for an extra, as an older openkino made them.
	src := job.Source{Path: "raw/Heat (1995)/Featurettes/Making Of.mkv", SizeBytes: 1, OSHash: "0000000000000001", ReleaseName: "Making Of"}
	if _, err := job.Create(e.Path("work", "making-of-1"), "making-of-1", src, job.Options{}); err != nil {
		t.Fatal(err)
	}
	out := e.step(0, "identify")
	msgs := map[string]stepResult{}
	for _, r := range out.Results {
		msgs[r.Item] = r
	}
	if r := msgs["making-of-1"]; r.Status != "done" || !strings.Contains(r.Message, "not a title of its own: an extra (Featurettes/)") {
		t.Errorf("the extra's job: %+v", out.Results)
	}
	if e.Exists("work", "making-of-1") {
		t.Error("the extra's job is still in work/")
	}

	e.runSteps("place")
	if e.Exists("raw", "Heat (1995)") {
		t.Error("Heat's folder is still in raw/")
	}
	for _, f := range []string{"Featurettes/Making Of.mkv", "Behind The Scenes/Shootout.mkv", heatRelease + ".tmp.mp4"} {
		if got, _ := filepath.Glob(e.Path("trash", "*", "raw", "Heat (1995)", f)); len(got) != 1 {
			t.Errorf("%s is not in the trash", f)
		}
	}
}

// TestDuplicateShowsBoth: two copies of a title in raw/: the question
// describes both, so the better one can be kept.
func TestDuplicateShowsBoth(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat (1995)/Heat.1995.mkv")
	e.AddRaw(testkit.Media(t, testkit.AV1AAC), "Heat 1995 again/Heat.1995.1080p.mp4")
	if out := e.step(0, "scan"); len(out.Results) != 2 {
		t.Fatalf("scan: %+v", out.Results)
	}
	a := e.Answer("s\n", "identify", "--json")
	// Which is "this file" depends on which job identify takes first.
	both := (strings.Contains(a.Stderr, "the other file: 320x180 h264 sdr, 0 min") && strings.Contains(a.Stderr, "this file:      320x180 av1 sdr, 0 min")) ||
		(strings.Contains(a.Stderr, "the other file: 320x180 av1 sdr, 0 min") && strings.Contains(a.Stderr, "this file:      320x180 h264 sdr, 0 min"))
	if !both || !strings.Contains(a.Stderr, "Heat.1995.mkv") || !strings.Contains(a.Stderr, "Heat.1995.1080p.mp4") {
		t.Errorf("question:\n%s", a.Stderr)
	}
	if _, err := os.Stat(e.Path("raw", "Heat 1995 again", "Heat.1995.1080p.mp4")); err != nil {
		t.Error("skipping removed a file")
	}
	if _, err := os.Stat(e.Path("raw", "Heat (1995)", "Heat.1995.mkv")); err != nil {
		t.Error("skipping removed a file")
	}
}

// TestQuestionsLast: ingest.sh first identifies all it can by itself, then
// asks the rest one after another, numbered.
func TestQuestionsLast(t *testing.T) {
	e := newEnv(t)
	e.installBinary()
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat.mkv") // two films called Heat
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat (1995) [imdbid-tt0113277]/[1986] Heat.mkv")
	r := e.script("1\n1\n")
	plan, asked, ok := strings.Cut(r.Stdout, "== plan: questions")
	if !ok {
		t.Fatalf("no questions phase:\n%s\n%s", r.Stdout, r.Stderr)
	}
	if !strings.Contains(plan, "Breaking Bad S01E04") || strings.Count(plan, "needs-human") < 2 {
		t.Errorf("the first pass did not identify what it could alone and leave the rest:\n%s", plan)
	}
	if strings.Contains(asked, "Breaking Bad S01E04") {
		t.Errorf("the questions pass took a clear job again:\n%s", asked)
	}
	for _, q := range []string{"── question 1 of 2 ──", "── question 2 of 2 ──"} {
		if !strings.Contains(r.Stderr, q) {
			t.Errorf("no %q in:\n%s", q, r.Stderr)
		}
	}
	if strings.Contains(r.Stderr, "of 3 ──") {
		t.Errorf("counted a clear job:\n%s", r.Stderr)
	}
	for _, id := range []string{"heat-1995-tt0113277", "heat-1986-"} {
		if got, _ := filepath.Glob(e.Path("library", "movies", id+"*")); len(got) != 1 {
			t.Errorf("%s is not in the library:\n%s\n%s", id, r.Stdout, r.Stderr)
		}
	}
}
