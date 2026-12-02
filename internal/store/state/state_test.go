package state

import (
	"testing"
	"time"
)

func TestStarted(t *testing.T) {
	const m = time.Minute
	for _, c := range []struct {
		name string
		p    Progress
		want bool
	}{
		{"nothing", Progress{}, false},
		{"a film, five minutes played", Progress{Position: 5 * m, Played: 5 * m, Duration: 120 * m}, true},
		{"a film, a peek at the start", Progress{Position: 2 * m, Played: 2 * m, Duration: 120 * m}, false},
		{"a film, jumped to the middle", Progress{Position: 60 * m, Played: 30 * time.Second, Duration: 120 * m}, false},
		{"a film, peeks that add up", Progress{Position: 3 * m, Played: 6 * m, Duration: 120 * m}, true},
		{"a short episode, a tenth of it", Progress{Position: 3 * m, Played: 2*m + 12*time.Second, Duration: 22 * m}, true},
		{"a short episode, less", Progress{Position: 3 * m, Played: 2 * m, Duration: 22 * m}, false},
		{"watched, even without a position", Progress{Watched: true}, true},
		{"cleared", Progress{Position: 0, Played: 0, Duration: 120 * m}, false},
		{"played, then back to the start", Progress{Position: 0, Played: 10 * m, Duration: 120 * m}, false},
	} {
		if got := c.p.Started(); got != c.want {
			t.Errorf("%s: %+v started = %v, want %v", c.name, c.p, got, c.want)
		}
	}
}
