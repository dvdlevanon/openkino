package e2e

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/state"
	statesqlite "github.com/dvdlevanon/openkino/internal/store/state/sqlite"
)

// TestRedo: a library video goes back into raw/, named after its release,
// and every trace of it is erased; ingesting again places it anew. A
// series left without episodes goes too.
func TestRedo(t *testing.T) {
	e := libraryEnv(t) // Heat and Breaking Bad S01E04, waiting for their encode

	if r := e.Run("redo", "--dry-run", "http://kino.lan:7777/watch/tt0113277"); r.Code != 0 ||
		!strings.Contains(r.Stdout, "would move library/movies/heat-1995-tt0113277/video.mp4 to raw/"+heatRelease+"/"+heatRelease+".mp4") {
		t.Fatalf("redo --dry-run: exit %d\n%s\n%s", r.Code, r.Stdout, r.Stderr)
	}
	if !e.Exists("library", "movies", "heat-1995-tt0113277", "meta.json") {
		t.Fatal("--dry-run changed the library")
	}
	if r := e.Run("redo", "nothing-here"); r.Code == 0 {
		t.Errorf("redo of nothing: exit 0\n%s", r.Stdout)
	}

	dana := newProfileAt(t, e, "Dana", "tt0113277")
	moved := filepath.Join(heatRelease, heatRelease+".mp4")
	r := e.Run("redo", "http://kino.lan:7777/watch/tt0113277")
	if r.Code != 0 || !strings.Contains(r.Stdout, "back in raw/"+filepath.ToSlash(moved)+": run ./ingest.sh") {
		t.Fatalf("redo: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if !e.Exists("raw", moved) || e.Exists("library", "movies", "heat-1995-tt0113277") {
		t.Fatal("Heat is not back in raw/, or still in the library")
	}
	if trashed, _ := filepath.Glob(e.Path("trash", "*", "library", "movies", "heat-1995-tt0113277")); len(trashed) != 0 {
		t.Errorf("Heat's folder kept in the trash: %v", trashed)
	}
	if jobs, _ := filepath.Glob(e.Path("work", "heat*")); len(jobs) != 0 {
		t.Errorf("Heat's job kept: %v", jobs)
	}
	if p := dana(); p != 0 {
		t.Errorf("Dana's progress in Heat kept: %d", p)
	}
	if q := e.Run("queue", "--ids"); strings.Contains(q.Stdout, "tt0113277") {
		t.Errorf("Heat still in the encode queue: %q", q.Stdout)
	}

	// Ingest again: a new job.
	only(t, e.step(0, "scan", "raw/"+filepath.ToSlash(moved)), "done")
	e.runSteps("place")
	if !e.Exists("library", "movies", "heat-1995-tt0113277", "video.mp4") || e.Exists("raw", heatRelease) {
		t.Error("Heat is not back in the library, or raw/ keeps it")
	}

	// The only episode of a series: the series folder goes too.
	if r := e.Run("redo", "tt0903747-s01e04"); r.Code != 0 {
		t.Fatalf("redo the episode: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if !e.Exists("raw", "Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND", "Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mp4") ||
		e.Exists("library", "series", "breaking-bad-2008-tt0903747") {
		t.Error("the episode is not in raw/, or the empty series stays")
	}
}

// newProfileAt makes a profile part way through a video, and returns how
// to read that progress again (0 when there is none).
func newProfileAt(t *testing.T, e *env, name, videoID string) func() time.Duration {
	t.Helper()
	ctx := context.Background()
	st, err := statesqlite.Open(ctx, e.Path("db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p, err := st.CreateProfile(ctx, name, "#3366ff", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveProgress(ctx, state.Progress{ProfileID: p.ID, VideoID: videoID, Position: time.Minute, Duration: time.Hour}); err != nil {
		t.Fatal(err)
	}
	return func() time.Duration {
		st, err := statesqlite.Open(ctx, e.Path("db", "state.db"), statesqlite.Options{})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		got, _ := st.Progress(ctx, p.ID, videoID)
		return got.Position
	}
}
