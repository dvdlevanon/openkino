package ingest

import (
	"testing"
	"time"
)

func TestTimeLeft(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "under a minute", 59 * time.Second: "under a minute", 7*time.Minute + 20*time.Second: "7m", 80 * time.Minute: "1h20m", 2 * time.Hour: "2h",
	} {
		if got := timeLeft(d); got != want {
			t.Errorf("%s: %q, want %q", d, got, want)
		}
	}
}
