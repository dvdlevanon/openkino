package e2e

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

// heatAudio is Heat's video as meta.json records it: its file, video codec,
// and audio tracks as "language codec channels".
func (e *env) heatAudio() (string, string, []string) {
	e.t.Helper()
	m, err := meta.LoadAs[*meta.Movie](e.Path("library", "movies", "heat-1995-tt0113277", "meta.json"))
	if err != nil {
		e.t.Fatal(err)
	}
	var audio []string
	for _, a := range m.Video.Probe.Audio {
		audio = append(audio, a.Language+" "+a.Codec+" "+strconv.Itoa(a.Channels))
	}
	return m.Video.File, m.Video.Probe.Video.Codec, audio
}

// TestAudioStopgap: a source whose AC-3 audio browsers cannot play, with
// the original language second, is placed as it is by ingest.sh (which
// leaves the slow work to encode.sh); encode.sh first gives it a stopgap:
// the video copied, the audio AAC with English first, one copy. Its encode
// then keeps that audio.
func TestAudioStopgap(t *testing.T) {
	e := newEnv(t)
	e.installBinary()
	e.AddRaw(testkit.Media(t, testkit.H264AC3), "Heat (1995)/"+heatRelease+".mkv")
	if r := e.script(""); r.Code != 0 || strings.Contains(r.Stdout, "stopgap") {
		t.Fatalf("ingest.sh: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if file, _, _ := e.heatAudio(); file != "video.mkv" {
		t.Fatalf("ingest.sh changed the audio: %s", file)
	}
	if r := e.Run("audio", "--dry-run"); r.Code != 0 || !strings.Contains(r.Stdout, "tt0113277: would make a stopgap") {
		t.Fatalf("audio --dry-run: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if r := e.Run("audio"); r.Code != 0 || !strings.Contains(r.Stdout, "stopgap until the encode: audio the browser does not play (ac3); the English track first") {
		t.Fatalf("audio: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	file, codec, audio := e.heatAudio()
	if file != "video.mp4" || codec != "h264" || strings.Join(audio, ", ") != "en aac 6, hi aac 2" {
		t.Errorf("after the stopgap: %s %s %v", file, codec, audio)
	}
	if e.Exists("library", "movies", "heat-1995-tt0113277", "video.mkv") || e.Exists("library", "movies", "heat-1995-tt0113277", ".video.stopgap.mp4") {
		t.Error("more than one copy left in Heat's folder")
	}
	if q := e.Run("queue", "--ids"); q.Stdout != "tt0113277\n" {
		t.Errorf("Heat left the encode queue: %q", q.Stdout)
	}
	// Again: nothing to do.
	if r := e.Run("audio"); r.Code != 0 || strings.Contains(r.Stdout, "done") {
		t.Errorf("audio again: exit %d\n%s", r.Code, r.Stdout)
	}
}

// TestAudioStopgapEncodeSh: encode.sh goes video by video: the stopgap
// first, then the encode, which keeps the stopgap's audio; then the next.
func TestAudioStopgapEncodeSh(t *testing.T) {
	e := newEnv(t)
	e.installBinary()
	e.AddRaw(testkit.Media(t, testkit.H264AC3), "Heat (1995)/"+heatRelease+".mkv")
	e.step(0, "scan")
	e.runSteps("place")
	r := runScript(t, e.Root, "encode.sh", "")
	stopgap := strings.Index(r.Stdout, "done        tt0113277: stopgap until the encode")
	if r.Code != 0 || stopgap < strings.Index(r.Stdout, "== encode tt0113277") || stopgap > strings.Index(r.Stdout, "done        tt0113277: encoded") {
		t.Fatalf("encode.sh: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	file, codec, audio := e.heatAudio()
	if file != "video.mp4" || codec != "av1" || strings.Join(audio, ", ") != "en aac 6, hi aac 2" {
		t.Errorf("after encode.sh: %s %s %v", file, codec, audio)
	}
	if e.Exists("library", "movies", "heat-1995-tt0113277", "video.mkv") {
		t.Error("the source is still in Heat's folder")
	}
}

// TestRefreshProbe: a meta.json written before the colour and audio
// details were kept is probed again by refresh, once.
func TestRefreshProbe(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	path := e.Path("library", "movies", "heat-1995-tt0113277", "meta.json")
	m, err := meta.LoadAs[*meta.Movie](path)
	if err != nil {
		t.Fatal(err)
	}
	m.Video.Probe.Video.PixFmt, m.Video.Probe.Video.Chroma, m.Video.Probe.Audio[0].Layout = "", "", ""
	if _, err := meta.Save(path, m); err != nil {
		t.Fatal(err)
	}
	if r := e.Run("refresh", "--dry-run"); !strings.Contains(r.Stdout, "tt0113277: probe: would probe video.mkv again") {
		t.Fatalf("refresh --dry-run:\n%s%s", r.Stdout, r.Stderr)
	}
	if r := e.Run("refresh"); !strings.Contains(r.Stdout, "done        tt0113277: probe: colour and audio details recorded") {
		t.Fatalf("refresh:\n%s%s", r.Stdout, r.Stderr)
	}
	m, _ = meta.LoadAs[*meta.Movie](path)
	if m.Video.Probe.Video.PixFmt != "yuv420p" || m.Video.Probe.Video.Chroma != "4:2:0" || m.Video.Probe.Audio[0].Layout != "stereo" {
		t.Errorf("after refresh: %+v", m.Video.Probe)
	}
	if r := e.Run("refresh"); strings.Contains(r.Stdout, "probe:") {
		t.Errorf("probed twice:\n%s", r.Stdout)
	}
}

// holdLock holds a lock directory as another openkino process would, until
// the test ends or release is called.
func holdLock(t *testing.T, dir string) (release func()) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	unlock, err := job.Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release = func() { once.Do(func() { _ = unlock() }) }
	t.Cleanup(release)
	return release
}

// TestStopgapBesideEncode: the audio stopgap runs while encode.sh encodes
// (another video); a video being encoded is skipped.
func TestStopgapBesideEncode(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AC3), "Heat (1995)/"+heatRelease+".mkv")
	e.step(0, "scan")
	e.runSteps("place")
	holdLock(t, e.Path("work", ".encode")) // encode.sh at work on something else
	r := e.Run("audio")
	if r.Code != 0 || !strings.Contains(r.Stdout, "done        tt0113277: stopgap until the encode") {
		t.Fatalf("audio beside an encode: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}

	// Heat itself being encoded: skipped, its encode fixes the audio.
	e2 := newEnv(t)
	e2.AddRaw(testkit.Media(t, testkit.H264AC3), "Heat (1995)/"+heatRelease+".mkv")
	e2.step(0, "scan")
	e2.runSteps("place")
	holdLock(t, e2.Path("work", ".locks", "tt0113277"))
	if r := e2.Run("audio"); r.Code != 0 || !strings.Contains(r.Stdout, "tt0113277: being encoded now") {
		t.Errorf("audio on a video being encoded: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
}

// TestEncodeShBusy: encode.sh stops at once when another runs, and skips a
// video the stopgap is changing, coming back to it when it is free.
func TestEncodeShBusy(t *testing.T) {
	e := waitingEnv(t) // Heat and Breaking Bad S01E04
	e.installBinary()
	release := holdLock(t, e.Path("work", ".encode"))
	r := runScript(t, e.Root, "encode.sh", "")
	if r.Code != 1 || !strings.Contains(r.Stdout, "stopped: another encode.sh is running") || strings.Count(r.Stdout, "== encode ") != 1 {
		t.Errorf("encode.sh beside another: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	release()

	// The stopgap holds Heat for a while: the episode goes first, then Heat.
	heat := holdLock(t, e.Path("work", ".locks", "tt0113277"))
	go func() { time.Sleep(3 * time.Second); heat() }()
	t.Setenv("OPENKINO_BUSY_WAIT", "2")
	r = runScript(t, e.Root, "encode.sh", "")
	if r.Code != 0 || !strings.Contains(r.Stdout, "waiting a minute: the audio stopgap is changing tt0113277") ||
		!strings.Contains(r.Stdout, "done: 2 encoded, nothing left to encode") {
		t.Errorf("encode.sh with a busy video: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
}
