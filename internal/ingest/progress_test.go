package ingest

import (
	"testing"
	"time"
)

func TestStepProgress(t *testing.T) {
	start := time.Date(2026, 11, 23, 15, 0, 0, 0, time.UTC)
	p := StepProgress{StartedAt: start, UpdatedAt: start.Add(10 * time.Minute), DoneMS: 30 * 60e3, TotalMS: 90 * 60e3, Speed: 2}
	if got := p.Percent(); got < 33.3 || got > 33.4 {
		t.Errorf("percent %v", got)
	}
	if eta, ok := p.ETA(); !ok || eta != 30*time.Minute { // 60 min of video at 2x
		t.Errorf("eta from speed: %v %v", eta, ok)
	}
	p.Speed = 0 // from the pace: 30 min of video in 10 min
	if eta, ok := p.ETA(); !ok || eta != 20*time.Minute {
		t.Errorf("eta from pace: %v %v", eta, ok)
	}
	if _, ok := (StepProgress{StartedAt: start, UpdatedAt: start, TotalMS: 1000}).ETA(); ok {
		t.Error("an ETA with nothing done")
	}
	if eta, ok := (StepProgress{DoneMS: 1000, TotalMS: 1000}).ETA(); !ok || eta != 0 {
		t.Errorf("done: %v %v", eta, ok)
	}

	dir := t.TempDir()
	if _, ok := LoadProgress(dir); ok {
		t.Error("progress in an empty folder")
	}
	if err := saveProgress(dir, p); err != nil {
		t.Fatal(err)
	}
	if got, ok := LoadProgress(dir); !ok || got != p {
		t.Errorf("round trip: %+v %v", got, ok)
	}
	clearProgress(dir)
	if _, ok := LoadProgress(dir); ok {
		t.Error("progress left after clearing")
	}
}
