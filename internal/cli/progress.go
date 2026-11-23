package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dvdlevanon/openkino/internal/ingest"
)

// words is a duration for people: "1h 12m", "33m", "45s".
func words(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
}

// clockOf is a position as "1:41:02".
func clockOf(ms int64) string {
	t := ms / 1000
	return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
}

// sizeOf is a file size as "1.2 GB" or "350 MB".
func sizeOf(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	default:
		return fmt.Sprintf("%d MB", n>>20)
	}
}

// describe is a step's progress in one line:
// "34% · 0:34:10 of 1:41:02 · 1.8x · 1.2 GB · ETA 33m".
func describe(p ingest.StepProgress) string {
	parts := []string{fmt.Sprintf("%.0f%%", p.Percent()), clockOf(p.DoneMS) + " of " + clockOf(p.TotalMS)}
	if p.Speed > 0 {
		parts = append(parts, fmt.Sprintf("%.2gx", p.Speed))
	}
	if p.SizeBytes > 0 {
		parts = append(parts, sizeOf(p.SizeBytes))
	}
	if eta, ok := p.ETA(); ok {
		parts = append(parts, "ETA "+words(eta))
	} else {
		parts = append(parts, "ETA unknown yet")
	}
	return strings.Join(parts, " · ")
}

// isTerminal reports whether w is a terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// liveProgress shows a long step's progress on w: one line redrawn about
// once a second on a terminal, else a line every 10%. done ends it.
func liveProgress(w io.Writer, now func() time.Time) (on func(string, ingest.StepProgress), done func()) {
	tty := isTerminal(w)
	var mu sync.Mutex
	var last time.Time
	lastTenth := -1
	drawn := false
	on = func(jobID string, p ingest.StepProgress) {
		mu.Lock()
		defer mu.Unlock()
		line := fmt.Sprintf("  %s: %s (running %s)", p.Step, describe(p), words(p.UpdatedAt.Sub(p.StartedAt)))
		if tty {
			if t := now(); t.Sub(last) >= time.Second || p.DoneMS >= p.TotalMS {
				last = t
				fmt.Fprintf(w, "\r\033[K%s", line)
				drawn = true
			}
			return
		}
		if tenth := int(p.Percent() / 10); tenth != lastTenth {
			lastTenth = tenth
			fmt.Fprintf(w, "%s %s\n", jobID, strings.TrimSpace(line))
		}
	}
	done = func() {
		mu.Lock()
		defer mu.Unlock()
		if drawn {
			fmt.Fprint(w, "\r\033[K")
			drawn = false
		}
	}
	return on, done
}
