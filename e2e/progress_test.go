package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/dvdlevanon/openkino/internal/job"
)

// TestJobsShowProgress: `openkino jobs` tells a running step from a
// waiting one, with the encode's progress and ETA; an encode that was
// stopped says how far it got; `openkino encode` reports as it goes.
func TestJobsShowProgress(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	id := only(t, e.step(0, "scan"), "done").Item
	e.runSteps("probe")
	dir := e.Path("work", id)

	if r := e.Run("jobs"); !strings.Contains(r.Stdout, "1 job: 1 waiting") || !regexp.MustCompile(`\n  state +waiting for encode\n`).MatchString(r.Stdout) {
		t.Errorf("waiting job:\n%s", r.Stdout)
	}

	// As a running encode leaves it: the lock held, progress written.
	started := time.Now().UTC().Add(-12 * time.Minute)
	progress := `{"step":"encode","pid":1,"started_at":"` + started.Format(time.RFC3339) + `","updated_at":"` +
		time.Now().UTC().Format(time.RFC3339) + `","done_ms":2050000,"total_ms":6062000,"speed":1.8,"size_bytes":1288490189}`
	if err := os.WriteFile(filepath.Join(dir, "progress.json"), []byte(progress), 0o644); err != nil {
		t.Fatal(err)
	}
	unlock, err := job.Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := e.Run("jobs")
	if !regexp.MustCompile(`\n  state +running encode\n  progress +34% · 0:34:10 of 1:41:02 · 1\.8x · 1\.2 GB · ETA 37m\n`).MatchString(r.Stdout) {
		t.Errorf("running job:\n%s", r.Stdout)
	}
	var listed []struct {
		Running *struct {
			Step     string `json:"step"`
			Progress *struct {
				DoneMS int64 `json:"done_ms"`
			} `json:"progress"`
		} `json:"running"`
	}
	r = e.Run("jobs", "--json")
	if err := jsonUnmarshal(r.Stdout, &listed); err != nil || len(listed) != 1 || listed[0].Running == nil ||
		listed[0].Running.Step != "encode" || listed[0].Running.Progress.DoneMS != 2050000 {
		t.Errorf("jobs --json: %v\n%s", err, r.Stdout)
	}

	// The process is gone (Ctrl-C, a crash): stopped, starts over.
	_ = unlock()
	if r := e.Run("jobs"); !strings.Contains(r.Stdout, "waiting for encode (stopped at 34% last time; starts over)") {
		t.Errorf("stopped job:\n%s", r.Stdout)
	}

	// Every line fits the width: cli.width in openkino.yaml, or --width.
	e.WriteConfig(e.Config() + "cli: {width: 60}\n")
	for _, args := range [][]string{{"jobs"}, {"jobs", "--width", "45"}} {
		r := e.Run(args...)
		max := 60
		if len(args) > 1 {
			max = 45
		}
		lines := strings.Split(strings.TrimSuffix(r.Stdout, "\n"), "\n")
		if r.Code != 0 || utf8.RuneCountInString(lines[1]) != max {
			t.Errorf("%v: exit %d, rule %q", args, r.Code, lines[1])
		}
		for _, l := range lines {
			if utf8.RuneCountInString(l) > max {
				t.Errorf("%v: line wider than %d: %q", args, max, l)
			}
		}
	}
	e.WriteConfig(e.Config())

	// The job's encode step leaves the video encode for encode.sh.
	r = e.Run("encode", id)
	if r.Code != 0 || !strings.Contains(r.Stdout, "video encode left for encode.sh") {
		t.Errorf("encode: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "progress.json")); !os.IsNotExist(err) {
		t.Errorf("progress.json left after the encode step: %v", err)
	}
	if r := e.Run("jobs"); !strings.Contains(r.Stdout, "waiting for meta") {
		t.Errorf("after encode:\n%s", r.Stdout)
	}

	// In the library, the queue lists it; a real encode reports as it goes
	// and cleans up after itself.
	e.runSteps("place")
	if r := e.Run("queue"); !strings.Contains(r.Stdout, "1 video(s) wait for their encode") || !strings.Contains(r.Stdout, "Heat (1995)") {
		t.Errorf("queue:\n%s", r.Stdout)
	}
	if r := e.Run("jobs"); !strings.Contains(r.Stdout, "1 video(s) in the library wait for their encode") {
		t.Errorf("jobs does not point to the queue:\n%s", r.Stdout)
	}
	r = e.Run("encode", "tt0113277")
	if r.Code != 0 || !strings.Contains(r.Stderr, "tt0113277 encode: 100% ") {
		t.Errorf("library encode: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if _, err := os.Stat(e.Path("work", ".encode", "progress.json")); !os.IsNotExist(err) {
		t.Errorf("progress.json left after the library encode: %v", err)
	}
	if r := e.Run("queue"); !strings.Contains(r.Stdout, "nothing waits for its encode") {
		t.Errorf("queue after the encode:\n%s", r.Stdout)
	}
}

func jsonUnmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }
