package e2e

import (
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
)

// TestWritesWhileReading: "find more" rewrites a video's subtitles in
// catalog.db and state.db while people keep browsing; nothing fails with
// "database is locked".
func TestWritesWhileReading(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	dana := s.newProfile("Dana")

	stop := make(chan struct{})
	var reads, failed atomic.Int64
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				for _, p := range []string{"/api/videos/tt0113277", "/api/titles", "/api/home", "/api/search?q=heat"} {
					if code := s.do(http.MethodGet, p, dana, nil, nil); code != http.StatusOK {
						failed.Add(1)
					}
					reads.Add(1)
				}
				if code := s.do(http.MethodPut, "/api/progress/tt0113277", dana, map[string]int64{"position_ms": 500, "duration_ms": 2000}, nil); code != http.StatusOK {
					failed.Add(1)
				}
			}
		})
	}
	for i := range 6 {
		lang := []string{"he", "en"}[i%2]
		var res struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if code := s.do(http.MethodPost, "/api/subtitles/tt0113277/requests", dana, map[string]string{"language": lang}, &res); code != http.StatusOK {
			t.Errorf("find more %s while reading: %d %s", lang, code, res.Error)
		}
	}
	close(stop)
	wg.Wait()
	if failed.Load() > 0 {
		t.Errorf("%d of %d reads and writes failed", failed.Load(), reads.Load())
	}
	t.Logf("%d reads alongside", reads.Load())
}
