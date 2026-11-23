package cli

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/job"
)

// labelWidth is the width of the label column of a job block, indent included.
const labelWidth = 14

// printJobs writes one block per job, with a line for each thing known
// about it, under a one-line count. No line is wider than width: long
// values wrap onto the next lines, and the longest are cut short.
func printJobs(w io.Writer, jobs []ingest.JobInfo, now time.Time, width int) {
	var b strings.Builder
	b.WriteString(fit(countJobs(jobs), width) + "\n")
	rule := strings.Repeat("─", width)
	for _, j := range jobs {
		b.WriteString(rule + "\n")
		where := "work/"
		if j.Failed {
			where = "failed/"
		}
		b.WriteString(fit(where+j.ID, width) + "\n")
		field := func(label, value string, maxLines int) {
			if value == "" {
				return
			}
			for i, l := range wrap(value, width-labelWidth, maxLines) {
				if i == 0 {
					l = fmt.Sprintf("  %-*s%s", labelWidth-2, label, l)
				} else {
					l = strings.Repeat(" ", labelWidth) + l
				}
				b.WriteString(l + "\n")
			}
		}
		field("state", jobState(j, now), 2)
		if j.Running != nil && j.Running.Progress != nil {
			field("progress", describe(*j.Running.Progress), 1)
		}
		field("title", j.Match, 1)
		field("source", j.Source, 3)
		if j.Running == nil {
			field("last error", j.Error, 4)
		}
	}
	fmt.Fprint(w, b.String())
}

// countJobs is the first line: "3 jobs: 1 running, 1 waiting, 1 failed".
func countJobs(jobs []ingest.JobInfo) string {
	if len(jobs) == 0 {
		return "no jobs: nothing waits in work/ or failed/"
	}
	var running, waiting, human, failed int
	for _, j := range jobs {
		switch {
		case j.Running != nil:
			running++
		case j.Failed || j.Status == job.StatusFailed:
			failed++
		case j.Status == job.StatusNeedsHuman:
			human++
		default:
			waiting++
		}
	}
	parts := []string{}
	for _, c := range []struct {
		n    int
		what string
	}{{running, "running"}, {waiting, "waiting"}, {human, "waiting for you"}, {failed, "failed"}} {
		if c.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c.n, c.what))
		}
	}
	noun := "jobs"
	if len(jobs) == 1 {
		noun = "job"
	}
	return fmt.Sprintf("%d %s: %s", len(jobs), noun, strings.Join(parts, ", "))
}

// jobState says what is happening to a job, in words.
func jobState(j ingest.JobInfo, now time.Time) string {
	switch {
	case j.Running != nil:
		s := "running " + j.Running.Step
		if !j.Running.Since.IsZero() {
			s += ", for " + words(now.Sub(j.Running.Since))
		}
		return s
	case j.Failed:
		return "failed: see failed/" + j.ID + "/reason.txt (openkino resolve fixes a wrong match)"
	case j.Status == job.StatusNeedsHuman:
		return "waiting for you: run ./ingest.sh on a terminal to answer, or openkino resolve"
	case j.Next == "":
		return "nothing left to do"
	}
	s := "waiting for " + j.Next
	if j.Stopped != nil {
		s += fmt.Sprintf(" (stopped at %.0f%% last time; starts over)", j.Stopped.Percent())
	}
	return s
}

// wrap splits s into lines of at most width characters, at spaces where
// it can; past maxLines the last line is cut short with "…".
func wrap(s string, width, maxLines int) []string {
	var lines []string
	rest := []rune(s)
	for len(rest) > 0 {
		if len(lines) == maxLines-1 {
			lines = append(lines, fit(string(rest), width))
			break
		}
		if len(rest) <= width {
			lines = append(lines, string(rest))
			break
		}
		cut := width
		for i := width; i > width/2; i-- {
			if rest[i] == ' ' {
				cut = i
				break
			}
		}
		lines = append(lines, strings.TrimRight(string(rest[:cut]), " "))
		rest = []rune(strings.TrimLeft(string(rest[cut:]), " "))
	}
	return lines
}

// fit cuts s to width characters, ending it with "…" when it was longer.
func fit(s string, width int) string {
	if utf8.RuneCountInString(s) <= width {
		return s
	}
	return string([]rune(s)[:width-1]) + "…"
}
