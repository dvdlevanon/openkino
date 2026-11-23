package ingest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// ProgressFile is where a long step reports how far it has got, in the
// job's folder, while it runs: `openkino jobs` reads it.
const ProgressFile = "progress.json"

// StepProgress is how far a long step (encode) has got.
type StepProgress struct {
	Step      string    `json:"step"`
	Item      string    `json:"item,omitempty"` // the job or video it is for
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"started_at"`
	UpdatedAt time.Time `json:"updated_at"`
	DoneMS    int64     `json:"done_ms"`  // of the video
	TotalMS   int64     `json:"total_ms"` // the video's length
	Speed     float64   `json:"speed,omitempty"`
	SizeBytes int64     `json:"size_bytes,omitempty"` // written so far
}

// Percent is how much is done, 0-100.
func (p StepProgress) Percent() float64 {
	if p.TotalMS <= 0 {
		return 0
	}
	return min(100, float64(p.DoneMS)*100/float64(p.TotalMS))
}

// ETA is the time left, from the encoder's speed, else from the pace so
// far; false when there is nothing to go by yet.
func (p StepProgress) ETA() (time.Duration, bool) {
	left := p.TotalMS - p.DoneMS
	if left <= 0 {
		return 0, p.TotalMS > 0
	}
	if p.Speed > 0 {
		return time.Duration(float64(left)/p.Speed) * time.Millisecond, true
	}
	if spent := p.UpdatedAt.Sub(p.StartedAt); p.DoneMS > 0 && spent > 0 {
		return time.Duration(float64(spent) * float64(left) / float64(p.DoneMS)), true
	}
	return 0, false
}

func saveProgress(dir string, p StepProgress) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, ProgressFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, ProgressFile))
}

// LoadProgress reads a job folder's progress file, if there is one.
func LoadProgress(dir string) (StepProgress, bool) {
	var p StepProgress
	data, err := os.ReadFile(filepath.Join(dir, ProgressFile))
	if err != nil || json.Unmarshal(data, &p) != nil {
		return StepProgress{}, false
	}
	return p, true
}

func clearProgress(dir string) {
	_ = os.Remove(filepath.Join(dir, ProgressFile))
}
