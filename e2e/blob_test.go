package e2e

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/layout"
	"github.com/dvdlevanon/openkino/internal/store/blob/local"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

// TestBlobStoreOnInitialisedRoot checks that the blob store and the layout
// created by `openkino init` agree: a job moved into the library is
// readable, and trashed files land in the root's trash/ directory.
func TestBlobStoreOnInitialisedRoot(t *testing.T) {
	e := newEnv(t)
	l, err := layout.New(e.Root)
	if err != nil {
		t.Fatal(err)
	}
	s, err := local.New(e.Root, local.Options{})
	if err != nil {
		t.Fatal(err)
	}

	e.AddRaw(testkit.Media(t, testkit.AV1AAC), "Heat (1995)/Heat.1995.mkv")
	if err := s.Move("raw/Heat (1995)", "work/job-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Move("work/job-1", "library/movies/heat-1995-tt0113277"); err != nil {
		t.Fatal(err)
	}
	f, err := s.Open("library/movies/heat-1995-tt0113277/Heat.1995.mkv")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()

	got, err := s.Trash("library/movies/heat-1995-tt0113277")
	if err != nil {
		t.Fatal(err)
	}
	want := "trash/" + time.Now().UTC().Format(time.DateOnly) + "/library/movies/heat-1995-tt0113277"
	if got != want || !strings.HasPrefix(e.Path(got), l.Trash()+"/") {
		t.Errorf("trashed to %q, want %q under %s", got, want, l.Trash())
	}
	if _, err := os.Stat(e.Path(got, "Heat.1995.mkv")); err != nil {
		t.Errorf("file not in trash: %v", err)
	}

	// The layout still verifies after all that.
	if problems := l.Verify(); len(problems) > 0 {
		t.Errorf("layout broken: %v", problems)
	}
}
