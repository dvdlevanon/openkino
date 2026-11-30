package encode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/testkit"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

var ctx = context.Background()

// fast settings: the clips are tiny, quality does not matter here.
var fast = Encoder{Options: Options{CRF: 50, Preset: 12}}

func probeFile(t *testing.T, path string) (*probe.Result, probe.Report) {
	t.Helper()
	r, err := probe.Prober{}.Probe(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	return r, probe.Check(r)
}

// encode encodes a fixture and probes the result, which must be compliant.
func encode(t *testing.T, e Encoder, name string) (Plan, *probe.Result, *probe.Result) {
	t.Helper()
	src := testkit.Media(t, name)
	in, rep := probeFile(t, src)
	dst := filepath.Join(t.TempDir(), "video.mp4")
	plan, err := e.Encode(ctx, src, dst, in, rep)
	if err != nil {
		t.Fatal(err)
	}
	out, outRep := probeFile(t, dst)
	if !outRep.Compliant() {
		t.Fatalf("%s after %s: %s", name, plan.Mode, outRep)
	}
	if d := out.DurationMS - in.DurationMS; d < -100 || d > 100 {
		t.Errorf("duration %d ms, source %d ms", out.DurationMS, in.DurationMS)
	}
	if out.Video.Width != in.Video.Width || out.Video.Height != in.Video.Height {
		t.Errorf("size %dx%d, source %dx%d", out.Video.Width, out.Video.Height, in.Video.Width, in.Video.Height)
	}
	entries, _ := os.ReadDir(filepath.Dir(dst))
	if len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
	return plan, in, out
}

func TestEncodeH264(t *testing.T) {
	plan, _, out := encode(t, fast, testkit.H264AAC)
	if plan.Mode != ModeEncode || out.Video.HDR != probe.SDR || out.Audio[0].Language != "en" || out.Audio[0].Channels != 2 {
		t.Errorf("%s: %+v", plan.Mode, out)
	}
}

func TestEncodeKeepsAudioTracks(t *testing.T) {
	plan, _, out := encode(t, fast, testkit.MultiAudio)
	want := []struct {
		codec, lang, title string
		channels           int
	}{
		{"aac", "en", "English 5.1", 6}, // already AAC: copied
		{"aac", "he", "Hebrew dub", 2},  // AC-3: converted, still stereo
	}
	if plan.Mode != ModeEncode || len(out.Audio) != 2 {
		t.Fatalf("%s: %+v", plan.Mode, out.Audio)
	}
	for i, w := range want {
		a := out.Audio[i]
		if a.Codec != w.codec || a.Language != w.lang || a.Title != w.title || a.Channels != w.channels {
			t.Errorf("audio %d = %+v, want %+v", i, a, w)
		}
	}
	if !slices.Contains(plan.Args, "-c:a:0") || plan.Args[slices.Index(plan.Args, "-c:a:0")+1] != "copy" ||
		plan.Args[slices.Index(plan.Args, "-c:a:1")+1] != "aac" {
		t.Errorf("args %v", plan.Args)
	}
}

func TestEncodeHDR10(t *testing.T) {
	_, in, out := encode(t, fast, testkit.HEVCHDR10)
	v := out.Video
	if v.Codec != "av1" || v.HDR != probe.HDR10 || v.ColorPrimaries != "bt2020" || v.ColorTransfer != "smpte2084" {
		t.Errorf("video %+v", v)
	}
	if !reflect.DeepEqual(v.Mastering, in.Video.Mastering) || !reflect.DeepEqual(v.ContentLight, in.Video.ContentLight) {
		t.Errorf("HDR10 metadata lost:\n got %+v %+v\nwant %+v %+v", v.Mastering, v.ContentLight, in.Video.Mastering, in.Video.ContentLight)
	}
}

func TestEncodeHLG(t *testing.T) {
	_, _, out := encode(t, fast, testkit.HEVCHLG)
	v := out.Video
	if v.Codec != "av1" || v.HDR != probe.HLG || v.ColorTransfer != "arib-std-b67" || v.ColorPrimaries != "bt2020" {
		t.Errorf("video %+v", v)
	}
}

func TestRemuxOnly(t *testing.T) {
	// AV1 + AAC without faststart: nothing is re-encoded.
	plan, in, out := encode(t, fast, testkit.AV1AACNoFaststart)
	if plan.Mode != ModeRemux || !out.Faststart || slices.Contains(plan.Args, "libsvtav1") || slices.Contains(plan.Args, "aac") {
		t.Errorf("%s %v", plan.Mode, plan.Args)
	}
	if out.SizeBytes > in.SizeBytes+4096 || out.SizeBytes < in.SizeBytes-4096 {
		t.Errorf("remux changed the size from %d to %d", in.SizeBytes, out.SizeBytes)
	}
}

func TestAudioOnly(t *testing.T) {
	// AV1 + Opus: the video is copied, the audio becomes AAC.
	plan, _, out := encode(t, fast, testkit.AV1Opus)
	if plan.Mode != ModeEncode || slices.Contains(plan.Args, "libsvtav1") || out.Audio[0].Codec != "aac" {
		t.Errorf("%s %v", plan.Mode, plan.Args)
	}
}

// TestChaptersStayOut: chapters in the source (an MKV's own, an MP4's text
// track) do not come out as a text track, the stream that made the media
// spec refuse the result: by remux and by full encode.
func TestChaptersStayOut(t *testing.T) {
	for _, f := range []string{testkit.AV1OpusChapters, testkit.H264Chapters} {
		_, _, out := encode(t, fast, f) // fails unless compliant
		if out.Extra != 0 {
			t.Errorf("%s: %d extra stream(s)", f, out.Extra)
		}
	}
}

func TestSubtitlesStayOut(t *testing.T) {
	src := testkit.Media(t, testkit.EmbeddedSubs)
	_, _, out := encode(t, fast, testkit.EmbeddedSubs)
	if len(out.Subtitles) != 0 {
		t.Errorf("subtitles inside the MP4: %+v", out.Subtitles)
	}

	in, _ := probeFile(t, src)
	dir := filepath.Join(t.TempDir(), "extracted")
	got, err := fast.ExtractSubtitles(ctx, src, dir, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != filepath.Join(dir, "embedded-0.srt") || got[0].Stream.Language != "en" ||
		got[1].Path != filepath.Join(dir, "embedded-1.srt") || got[1].Stream.Language != "" {
		t.Fatalf("extracted %+v", got)
	}
	for i, fixture := range []string{"en.utf8.srt", "he.utf8.srt"} {
		data, err := os.ReadFile(got[i].Path)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := os.ReadFile(testkit.Testdata(t, "subs", fixture))
		if firstCue(string(data)) != firstCue(string(want)) {
			t.Errorf("%s: first cue %q, want %q", got[i].Path, firstCue(string(data)), firstCue(string(want)))
		}
	}

	// No text subtitles: nothing to do.
	h, _ := probeFile(t, testkit.Media(t, testkit.H264AAC))
	if got, err := fast.ExtractSubtitles(ctx, testkit.Media(t, testkit.H264AAC), dir, h); err != nil || got != nil {
		t.Errorf("ExtractSubtitles(no subs) = %v, %v", got, err)
	}
}

// firstCue returns the text of the first cue of an SRT file.
func firstCue(srt string) string {
	srt = strings.TrimPrefix(strings.ReplaceAll(srt, "\r\n", "\n"), "\ufeff")
	blocks := strings.SplitN(srt, "\n\n", 2)
	lines := strings.Split(blocks[0], "\n")
	if len(lines) < 3 {
		return ""
	}
	return strings.Join(lines[2:], "\n")
}

func TestNothingToDoAndFatal(t *testing.T) {
	r, rep := probeFile(t, testkit.Media(t, testkit.AV1AAC))
	dst := filepath.Join(t.TempDir(), "video.mp4")
	if _, err := fast.Encode(ctx, testkit.Media(t, testkit.AV1AAC), dst, r, rep); !errors.Is(err, ErrNothingToDo) {
		t.Errorf("compliant source: %v", err)
	}
	r, rep = probeFile(t, testkit.Media(t, testkit.Truncated))
	if _, err := fast.Encode(ctx, testkit.Media(t, testkit.Truncated), dst, r, rep); err == nil || !strings.Contains(err.Error(), "cut short") {
		t.Errorf("truncated source: %v", err)
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dst written: %v", err)
	}
}

func TestFailureLeavesNothing(t *testing.T) {
	src := testkit.Media(t, testkit.H264AAC)
	r, rep := probeFile(t, src)
	dir := t.TempDir()
	dst := filepath.Join(dir, "video.mp4")

	// ffmpeg fails part way: a missing input.
	if _, err := fast.Encode(ctx, filepath.Join(dir, "gone.mkv"), dst, r, rep); err == nil || !strings.Contains(err.Error(), "ffmpeg:") {
		t.Errorf("Encode(missing input) = %v", err)
	}
	// Cancelled.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fast.Encode(cctx, src, dst, r, rep); !errors.Is(err, context.Canceled) {
		t.Errorf("Encode(cancelled) = %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}

	// An existing destination is never replaced.
	if err := os.WriteFile(dst, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := fast.Encode(ctx, src, dst, r, rep); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("Encode(existing) = %v", err)
	}
	if data, _ := os.ReadFile(dst); string(data) != "keep me" {
		t.Error("destination replaced")
	}

	e := fast
	e.Bin = "no-such-ffmpeg"
	if _, err := e.Encode(ctx, src, filepath.Join(dir, "x.mp4"), r, rep); err == nil || !strings.Contains(err.Error(), "no-such-ffmpeg not found on PATH") {
		t.Errorf("no ffmpeg: %v", err)
	}
}

func TestProgress(t *testing.T) {
	var last Progress
	calls := 0
	e := fast
	e.Progress = func(p Progress) { last, calls = p, calls+1 }
	encode(t, e, testkit.H264AAC)
	if calls == 0 || last.Total < 1900*time.Millisecond || last.Done != last.Total || last.SizeBytes <= 0 || last.Speed <= 0 {
		t.Errorf("progress: %d calls, last %+v", calls, last)
	}
}

func TestReadProgress(t *testing.T) {
	in := "frame=10\nout_time_us=N/A\ntotal_size=48\nspeed=N/A\nprogress=continue\n" +
		"out_time_us=30000000\ntotal_size=1048576\nspeed=1.82x\nprogress=continue\n" +
		"out_time_us=59000000\ntotal_size=2097152\nspeed= 2.1x\nprogress=end\n"
	var got []Progress
	readProgress(strings.NewReader(in), time.Minute, func(p Progress) { got = append(got, p) })
	want := []Progress{
		{Total: time.Minute, SizeBytes: 48},
		{Done: 30 * time.Second, Total: time.Minute, Speed: 1.82, SizeBytes: 1 << 20},
		{Done: time.Minute, Total: time.Minute, Speed: 2.1, SizeBytes: 2 << 20}, // end: all of it
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestPlanArgs(t *testing.T) {
	hdr := &probe.Result{
		Container: "matroska",
		Video: probe.Video{Index: 0, Codec: "hevc", PixFmt: "yuv420p10le", BitDepth: 10, Chroma: "4:2:0", Width: 3840, Height: 2160,
			HDR: probe.HDR10, ColorPrimaries: "bt2020", ColorTransfer: "smpte2084", ColorSpace: "bt2020nc",
			Mastering: &probe.Mastering{RedX: "35400/50000", RedY: "14600/50000", GreenX: "8500/50000", GreenY: "39850/50000",
				BlueX: "6550/50000", BlueY: "2300/50000", WhiteX: "15635/50000", WhiteY: "16450/50000",
				MinLuminance: "50/10000", MaxLuminance: "40000000/10000"},
			ContentLight: &probe.ContentLight{MaxCLL: 1213, MaxFALL: 416}},
		Audio: []probe.Audio{
			{Index: 0, StreamIndex: 1, Codec: "truehd", Channels: 8},
			{Index: 1, StreamIndex: 3, Codec: "aac", Channels: 2},
		},
	}
	e := Encoder{Options: Options{CRF: 28, Preset: 5}}
	p, err := e.MakePlan(hdr, probe.Check(hdr))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-map", "0:0", "-map", "0:1", "-map", "0:3", "-map_metadata:g", "-1", "-map_chapters", "-1",
		"-c:v", "libsvtav1", "-crf", "28", "-preset", "5", "-pix_fmt", "yuv420p10le",
		"-color_primaries", "bt2020", "-color_trc", "smpte2084", "-colorspace", "bt2020nc",
		"-svtav1-params", "enable-hdr=1:mastering-display=G(0.1700,0.7970)B(0.1310,0.0460)R(0.7080,0.2920)WP(0.3127,0.3290)L(4000.0000,0.0050):content-light=1213,416",
		"-c:a:0", "aac", "-b:a:0", "512k",
		"-c:a:1", "copy",
		"-movflags", "+faststart", "-f", "mp4",
	}
	if p.Mode != ModeEncode || !slices.Equal(p.Args, want) {
		t.Errorf("args\n got %q\nwant %q", p.Args, want)
	}
	for ch, want := range map[int]string{1: "128k", 2: "128k", 6: "384k", 8: "512k"} {
		if got := aacBitrate(ch); got != want {
			t.Errorf("aacBitrate(%d) = %s", ch, got)
		}
	}
}

// TestShapedPlan: a stopgap copies the video and fixes only the audio; the
// track in the first language moves to the front as the default.
func TestShapedPlan(t *testing.T) {
	r := &probe.Result{
		Container: "matroska",
		Video:     probe.Video{Index: 0, Codec: "h264", PixFmt: "yuv420p", BitDepth: 8, Chroma: "4:2:0", Width: 1280, Height: 720},
		Audio: []probe.Audio{
			{Index: 0, StreamIndex: 1, Codec: "ac3", Channels: 2, Language: "hi"},
			{Index: 1, StreamIndex: 2, Codec: "ac3", Channels: 6, Language: "en"},
		},
	}
	e := Encoder{Options: Options{CRF: 28, Preset: 5}}
	p, err := e.MakeShapedPlan(r, probe.Check(r), Shape{CopyVideo: true, FirstAudio: "en"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-map", "0:0", "-map", "0:2", "-map", "0:1", "-map_metadata:g", "-1", "-map_chapters", "-1",
		"-c:v", "copy",
		"-c:a:0", "aac", "-b:a:0", "384k", "-disposition:a:0", "default",
		"-c:a:1", "aac", "-b:a:1", "128k", "-disposition:a:1", "0",
		"-movflags", "+faststart", "-f", "mp4",
	}
	if !slices.Equal(p.Args, want) {
		t.Errorf("args\n got %q\nwant %q", p.Args, want)
	}

	// No track in the language, or none asked for: the order stays.
	for _, lang := range []string{"", "he"} {
		p, err := e.MakeShapedPlan(r, probe.Check(r), Shape{CopyVideo: true, FirstAudio: lang})
		if err != nil || !slices.Contains(p.Args, "0:1") || slices.Index(p.Args, "0:1") > slices.Index(p.Args, "0:2") || slices.Contains(p.Args, "-disposition:a:0") {
			t.Errorf("FirstAudio %q: %q %v", lang, p.Args, err)
		}
	}
}

func TestAudioOrder(t *testing.T) {
	a := []probe.Audio{{Index: 0, Language: "hi"}, {Index: 1, Language: "de"}, {Index: 2, Language: "en"}, {Index: 3, Language: "en"}}
	for _, c := range []struct {
		lang string
		want []int
	}{
		{"", []int{0, 1, 2, 3}},
		{"hi", []int{0, 1, 2, 3}},
		{"en", []int{2, 0, 1, 3}},
		{"fr", []int{0, 1, 2, 3}},
	} {
		var got []int
		for _, x := range AudioOrder(a, c.lang) {
			got = append(got, x.Index)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("AudioOrder(%q) = %v, want %v", c.lang, got, c.want)
		}
	}
	if a[0].Index != 0 || a[2].Index != 2 {
		t.Error("AudioOrder changed its argument")
	}
}

func TestConcat(t *testing.T) {
	src := testkit.Media(t, testkit.MultiAudio)
	in, _ := probeFile(t, src)
	dir := t.TempDir()
	// Two parts, one with a quote in its name.
	a, b := filepath.Join(dir, "Film CD1.mkv"), filepath.Join(dir, "Film's CD2.mkv")
	testkit.Copy(t, src, a)
	testkit.Copy(t, src, b)
	out := filepath.Join(dir, "Film.mkv")
	if err := (Encoder{}).Concat(ctx, []string{a, b}, out); err != nil {
		t.Fatal(err)
	}
	got, _ := probeFile(t, out)
	if d := got.DurationMS - 2*in.DurationMS; d < -200 || d > 200 {
		t.Errorf("joined %d ms, parts %d ms each", got.DurationMS, in.DurationMS)
	}
	if got.Video.Codec != in.Video.Codec || len(got.Audio) != len(in.Audio) {
		t.Errorf("joined streams: %+v %d audio; parts %+v %d", got.Video.Codec, len(got.Audio), in.Video.Codec, len(in.Audio))
	}
	if err := (Encoder{}).Concat(ctx, []string{filepath.Join(dir, "nothing.mkv"), a}, filepath.Join(dir, "bad.mkv")); err == nil {
		t.Error("a missing part joined")
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.mkv")); err == nil {
		t.Error("a failed join left its file")
	}
}
