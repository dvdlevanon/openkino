package cli

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/dvdlevanon/openkino/internal/ingest"
)

func TestPrintJobs(t *testing.T) {
	now := time.Date(2026, 11, 23, 20, 0, 0, 0, time.UTC)
	jobs := []ingest.JobInfo{
		{
			ID: "cast-away-tom-hanks-adventure-2000-eng-rus-multi-9c1d87d1", Status: "active", Next: "encode",
			Match:  "tt0162222 Cast Away",
			Source: "raw/Cast Away Tom Hanks - Adventure 2000 Eng Rus Multi Subs 1080p [H264-mp4]/Cast Away Tom Hanks - Adventure 2000 Eng Rus Multi Subs 1080p [H264-mp4].mp4",
			Error:  "encode: ffmpeg: an old error, hidden while it runs",
			Running: &ingest.Running{Step: "encode", Since: now.Add(-time.Minute), Progress: &ingest.StepProgress{
				Step: "encode", DoneMS: 176000, TotalMS: 8626000, Speed: 3.8, SizeBytes: 48 << 20,
				StartedAt: now.Add(-time.Minute), UpdatedAt: now,
			}},
		},
		{
			ID: "the-hunt-for-eagle-one-crash-point-2006-720p-web-2714931a", Status: "active", Next: "encode",
			Source: "raw/The Hunt for Eagle One - Crash Point (2006) 720p WEB-DL x264 Eng Subs [Dual Audio] [Hindi DD 2.0 - English 5.1]/The Hunt for Eagle One - Crash Point (2006) 720p WEB-DL x264 Eng Subs [Dual Audio] [Hindi DD 2.0 - English 5.1].mkv",
			Error:  "encode: ffmpeg: Error while opening encoder for output stream #0:0 - maybe incorrect parameters such as bit_rate, rate, width or height",
		},
		{ID: "heat-1995-1a2b3c4d", Status: "needs-human", Source: "raw/Heat.mkv"},
		{ID: "broken-5e6f7a8b", Status: "failed", Failed: true, Source: "raw/broken.mkv", Error: "probe: not a readable video"},
	}
	for _, width := range []int{150, 80, 40} {
		var b strings.Builder
		printJobs(&b, jobs, now, width)
		out := b.String()
		t.Logf("width %d:\n%s", width, out)
		for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
			if n := utf8.RuneCountInString(l); n > width {
				t.Errorf("width %d: a line of %d: %q", width, n, l)
			}
		}
		for _, want := range []string{"4 jobs: 1 running, 1 waiting, 1 waiting for you, 1 failed", "running encode, for 1m",
			"waiting for encode", "failed: see failed/broken-5e6f7a8b"} {
			if width == 150 && !strings.Contains(out, want) {
				t.Errorf("no %q in\n%s", want, out)
			}
		}
		if strings.Contains(out, "hidden while it runs") {
			t.Errorf("a running job's old error is shown")
		}
	}
}

func TestWrap(t *testing.T) {
	for _, c := range []struct {
		s        string
		width, n int
		want     []string
	}{
		{"short", 10, 3, []string{"short"}},
		{"one two three four", 9, 3, []string{"one two", "three", "four"}},
		{"abcdefghijkl", 5, 3, []string{"abcde", "fghij", "kl"}},
		{"one two three four five", 9, 2, []string{"one two", "three fo…"}},
	} {
		if got := wrap(c.s, c.width, c.n); strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("wrap(%q, %d, %d) = %q, want %q", c.s, c.width, c.n, got, c.want)
		}
	}
}
