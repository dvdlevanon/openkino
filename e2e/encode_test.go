package e2e

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
	statesqlite "github.com/dvdlevanon/openkino/internal/store/state/sqlite"
	"github.com/dvdlevanon/openkino/internal/testkit"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

// TestDeferredEncode: ingest.sh puts titles in the library with their
// source as it came, served at once and with one copy; encode.sh encodes
// them later, in the queue's order, deleting each source once its encode
// is verified.
func TestDeferredEncode(t *testing.T) {
	e := newEnv(t)
	e.installBinary()
	e.addHeat()
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	if r := e.script(""); r.Code != 0 {
		t.Fatalf("ingest.sh: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	heat := e.Path("library", "movies", "heat-1995-tt0113277")
	episode := e.Path("library", "series", "breaking-bad-2008-tt0903747", "s01", "e04")

	// One copy: the source moved into the library; nothing in raw/ or the trash.
	if !e.Exists("library", "movies", "heat-1995-tt0113277", "video.mkv") || e.Exists("raw", "Heat (1995)", heatRelease+".mkv") {
		t.Fatal("Heat's source did not move into the library")
	}
	if copies, _ := filepath.Glob(e.Path("trash", "*", "raw", "*", "*.mkv")); len(copies) != 0 {
		t.Errorf("a copy of a source is in the trash: %v", copies)
	}
	// Its embedded subtitles were extracted during ingest.
	ep, err := meta.LoadAs[*meta.Episode](filepath.Join(episode, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	embedded := 0
	for _, s := range ep.Video.Subtitles {
		if s.Source == meta.SourceEmbedded {
			embedded++
		}
	}
	if embedded == 0 {
		t.Errorf("no embedded subtitles before the encode: %+v", ep.Video.Subtitles)
	}

	// Playable (as far as the browser goes) at once.
	s := e.serve()
	resp, body := fetch(t, s.URL+"/media/tt0113277/video", nil)
	src, _ := os.ReadFile(filepath.Join(heat, "video.mkv"))
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "video/x-matroska" || len(body) != len(src) {
		t.Errorf("the source as served: %d %s, %d bytes", resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
	}
	s.stop()
	if r := e.Run("check"); r.Code != 0 {
		t.Errorf("check counts a waiting title as a problem:\n%s", r.Stdout)
	}

	// The order people gave it: the episode first.
	q := e.Run("queue", "--ids")
	if ids := strings.Fields(q.Stdout); len(ids) != 2 {
		t.Fatalf("queue: %q", q.Stdout)
	}
	setOrder(t, e.Path("db", "state.db"), "tt0903747-s01e04")
	if q := e.Run("queue", "--ids"); q.Stdout != "tt0903747-s01e04\ntt0113277\n" {
		t.Fatalf("queue after ordering: %q", q.Stdout)
	}

	r := runScript(t, e.Root, "encode.sh", "", "--limit", "1")
	if r.Code != 0 || !strings.Contains(r.Stdout, "== encode tt0903747-s01e04") || !strings.Contains(r.Stdout, "done: 1 encoded (--limit 1)") {
		t.Fatalf("encode.sh --limit 1: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if !e.Exists("library", "series", "breaking-bad-2008-tt0903747", "s01", "e04", "video.mp4") ||
		e.Exists("library", "series", "breaking-bad-2008-tt0903747", "s01", "e04", "video.mkv") ||
		!e.Exists("library", "movies", "heat-1995-tt0113277", "video.mkv") {
		t.Error("--limit 1 did not encode just the episode")
	}

	// An encode cut short just before the swap: the next run keeps the
	// verified encode. One left half-written is thrown away.
	if err := os.WriteFile(filepath.Join(heat, ".video.encoding.mp4"), []byte("half"), 0o644); err != nil {
		t.Fatal(err)
	}
	r = runScript(t, e.Root, "encode.sh", "")
	if r.Code != 0 || !strings.Contains(r.Stdout, "done: 1 encoded, nothing left to encode") {
		t.Fatalf("encode.sh: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	m, err := meta.LoadAs[*meta.Movie](filepath.Join(heat, "meta.json"))
	if err != nil || m.Video.File != "video.mp4" || m.Video.Probe.Video.Codec != "av1" {
		t.Errorf("Heat after encode.sh: %+v %v", m.Video, err)
	}
	for _, f := range []string{"video.mkv", ".video.encoding.mp4", "video.mp4.partial"} {
		if _, err := os.Stat(filepath.Join(heat, f)); !os.IsNotExist(err) {
			t.Errorf("%s left in Heat's folder", f)
		}
	}
	// The catalog was rebuilt: the UI serves the encode.
	s = e.serve()
	if resp, _ := fetch(t, s.URL+"/media/tt0113277/video", nil); resp.Header.Get("Content-Type") != "video/mp4" {
		t.Errorf("after the encode, served as %s", resp.Header.Get("Content-Type"))
	}
	s.stop()

	// Nothing left: encode.sh says so.
	if r := runScript(t, e.Root, "encode.sh", ""); r.Code != 0 || !strings.Contains(r.Stdout, "done: 0 encoded, nothing left") {
		t.Errorf("encode.sh with an empty queue: exit %d\n%s", r.Code, r.Stdout)
	}
}

// TestEncodeSwapCutShort: a crash after the encoded file was renamed into
// place but before meta.json said so: the next encode finishes the swap

// TestChapters: a film whose source has chapters is placed (a remux at
// ingest) and an episode's is encoded later, and neither fails: the
// chapters stay out of video.mp4 (an MP4 makes them a text track, which
// the media spec refuses) and are kept in meta.json instead.
func TestChapters(t *testing.T) {
	e := newEnv(t)
	e.installBinary()
	e.AddRaw(testkit.Media(t, testkit.AV1OpusChapters), "Heat (1995)/"+heatRelease+".mkv")
	e.AddRaw(testkit.Media(t, testkit.H264Chapters), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mp4")
	if r := e.script(""); r.Code != 0 {
		t.Fatalf("ingest.sh: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if r := runScript(t, e.Root, "encode.sh", ""); r.Code != 0 || !strings.Contains(r.Stdout, "done: 1 encoded") {
		t.Fatalf("encode.sh: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	want := []meta.Chapter{{StartMS: 0, EndMS: 1000, Title: "Opening"}, {StartMS: 1000, EndMS: 2000, Title: "The End"}}
	for _, dir := range []string{
		e.Path("library", "movies", "heat-1995-tt0113277"),
		e.Path("library", "series", "breaking-bad-2008-tt0903747", "s01", "e04"),
	} {
		doc, err := meta.Load(filepath.Join(dir, "meta.json"))
		if err != nil {
			t.Fatal(err)
		}
		var v *meta.Video
		switch x := doc.(type) {
		case *meta.Movie:
			v = x.Video
		case *meta.Episode:
			v = x.Video
		}
		if v == nil || v.File != "video.mp4" || !reflect.DeepEqual(v.Chapters, want) {
			t.Errorf("%s: video %+v", dir, v)
			continue
		}
		r, err := probe.Prober{}.Probe(context.Background(), filepath.Join(dir, "video.mp4"))
		if err != nil || r.Extra != 0 || !probe.Check(r).Compliant() {
			t.Errorf("%s/video.mp4: %+v, %v", dir, r, err)
		}
	}
}

// without encoding again.
func TestEncodeSwapCutShort(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	heat := e.Path("library", "movies", "heat-1995-tt0113277")
	testkit.Copy(t, testkit.Media(t, testkit.AV1AAC), filepath.Join(heat, "video.mp4")) // as long as the source: same clip set
	r := only(t, e.step(0, "encode", "tt0113277"), "done")
	m, _ := meta.LoadAs[*meta.Movie](filepath.Join(heat, "meta.json"))
	if r.Message != "finished an encode cut short" || m.Video.File != "video.mp4" || e.Exists("library", "movies", "heat-1995-tt0113277", "video.mkv") {
		t.Errorf("encode after a cut-short swap: %+v, %+v", r, m.Video)
	}
}

// setOrder saves the encode queue's order, as the UI does.
func setOrder(t *testing.T, path string, ids ...string) {
	t.Helper()
	ctx := context.Background()
	st, err := statesqlite.Open(ctx, path, statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetEncodeOrder(ctx, ids); err != nil {
		t.Fatal(err)
	}
}
