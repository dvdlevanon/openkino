package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/ingest"
)

func TestDescribe(t *testing.T) {
	start := time.Date(2026, 11, 23, 15, 0, 0, 0, time.UTC)
	p := ingest.StepProgress{Step: "encode", StartedAt: start, UpdatedAt: start.Add(12 * time.Minute),
		DoneMS: (34*60 + 10) * 1000, TotalMS: (101*60 + 2) * 1000, Speed: 1.8, SizeBytes: 1288490189}
	if got, want := describe(p), "34% · 0:34:10 of 1:41:02 · 1.8x · 1.2 GB · ETA 37m"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	p.Speed, p.DoneMS, p.SizeBytes = 0, 0, 5<<20
	if got := describe(p); !strings.HasSuffix(got, "5 MB · ETA unknown yet") {
		t.Errorf("no speed: %q", got)
	}
	for d, want := range map[time.Duration]string{45 * time.Second: "45s", 33 * time.Minute: "33m", 72 * time.Minute: "1h 12m", 0: "0s"} {
		if got := words(d); got != want {
			t.Errorf("words(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestLiveProgressNotATerminal(t *testing.T) {
	var out bytes.Buffer
	on, done := liveProgress(&out, time.Now)
	for _, pct := range []int64{0, 3, 9, 10, 15, 20, 100} {
		on("job1", ingest.StepProgress{Step: "encode", DoneMS: pct * 10, TotalMS: 1000})
	}
	done()
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[0], "job1 encode: 0%") || !strings.HasPrefix(lines[3], "job1 encode: 100%") {
		t.Errorf("got:\n%s", out.String())
	}
}
