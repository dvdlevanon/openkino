package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

	if r := e.Run("jobs"); !strings.Contains(r.Stdout, "next: encode  raw/") {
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
	if !strings.Contains(r.Stdout, "RUNNING encode: 34% · 0:34:10 of 1:41:02 · 1.8x · 1.2 GB · ETA 37m") {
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
	if r := e.Run("jobs"); !strings.Contains(r.Stdout, "next: encode (stopped at 34%; starts over)") {
		t.Errorf("stopped job:\n%s", r.Stdout)
	}

	// A real encode reports as it goes and cleans up after itself.
	r = e.Run("encode", id)
	if r.Code != 0 || !strings.Contains(r.Stderr, id+" encode: 100% ") {
		t.Errorf("encode: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "progress.json")); !os.IsNotExist(err) {
		t.Errorf("progress.json left after the encode: %v", err)
	}
	if r := e.Run("jobs"); !strings.Contains(r.Stdout, "next: meta  raw/") {
		t.Errorf("after encode:\n%s", r.Stdout)
	}
}

func jsonUnmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }
