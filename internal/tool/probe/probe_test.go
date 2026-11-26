package probe

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

var ctx = context.Background()

// TestFixtures probes every generated clip with the real ffprobe and checks
// what it found and what the media spec makes of it.
func TestFixtures(t *testing.T) {
	stereo := func(lang string) []Audio {
		return []Audio{{Index: 0, StreamIndex: 1, Codec: "aac", Channels: 2, ChannelLayout: "stereo", SampleRate: 48000, Language: lang}}
	}
	tests := []struct {
		file      string
		container string
		faststart bool
		video     string // codec/pixfmt/hdr
		audio     []Audio
		subs      int
		report    string
	}{
		{testkit.H264AAC, "matroska", false, "h264/yuv420p/sdr", stereo("en"), 0,
			"video: codec is h264, not AV1, 8-bit, not 10-bit; remux: container is matroska, not MP4"},
		{testkit.AV1AAC, "mp4", true, "av1/yuv420p10le/sdr", nil, 0, "compliant"},
		{testkit.AV1AACNoFaststart, "mp4", false, "av1/yuv420p10le/sdr", nil, 0, "remux: no faststart (index at the end)"},
		{testkit.AV1Opus, "matroska", false, "av1/yuv420p10le/sdr",
			[]Audio{{Index: 0, StreamIndex: 1, Codec: "opus", Channels: 2, ChannelLayout: "stereo", SampleRate: 48000}}, 0,
			"audio 0: opus, not AAC; remux: container is matroska, not MP4"},
		{testkit.MultiAudio, "matroska", false, "h264/yuv420p/sdr", []Audio{
			{Index: 0, StreamIndex: 1, Codec: "aac", Channels: 6, ChannelLayout: "5.1", SampleRate: 48000, Language: "en", Title: "English 5.1", Default: true},
			{Index: 1, StreamIndex: 2, Codec: "ac3", Channels: 2, ChannelLayout: "stereo", SampleRate: 48000, BitRate: 96000, Language: "he", Title: "Hebrew dub"},
		}, 0, "video: codec is h264, not AV1, 8-bit, not 10-bit; audio 1: ac3, not AAC; remux: container is matroska, not MP4"},
		{testkit.EmbeddedSubs, "matroska", false, "h264/yuv420p/sdr", stereo(""), 2,
			"video: codec is h264, not AV1, 8-bit, not 10-bit; remux: container is matroska, not MP4, 2 subtitle stream(s) inside (kept as separate files)"},
		{testkit.HEVCHDR10, "matroska", false, "hevc/yuv420p10le/hdr10", stereo(""), 0,
			"video: codec is hevc, not AV1; remux: container is matroska, not MP4"},
		{testkit.HEVCHLG, "matroska", false, "hevc/yuv420p10le/hlg", stereo(""), 0,
			"video: codec is hevc, not AV1; remux: container is matroska, not MP4"},
		{testkit.Truncated, "matroska", false, "h264/yuv420p/sdr", stereo("en"), 0,
			"cannot be used: the file is cut short: it should last 2.0s but ends at 0.9s"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			path := testkit.Media(t, tt.file)
			r, err := Prober{}.Probe(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			fi, _ := os.Stat(path)
			v := r.Video
			if r.Container != tt.container || r.Faststart != tt.faststart || r.SizeBytes != fi.Size() ||
				v.Codec+"/"+v.PixFmt+"/"+v.HDR != tt.video || v.Width != 320 || v.Height != 180 || v.FPS != 24 ||
				r.DurationMS < 1990 || r.DurationMS > 2030 || len(r.Subtitles) != tt.subs {
				t.Errorf("got %+v", r)
			}
			if tt.audio != nil {
				// The default flag is up to the muxer; compare it only where the test sets it.
				got := r.Audio
				if !tt.audio[0].Default {
					got = clearDefault(got)
				}
				if !reflect.DeepEqual(got, tt.audio) {
					t.Errorf("audio\n got %+v\nwant %+v", r.Audio, tt.audio)
				}
			}
			if got := Check(r).String(); got != tt.report {
				t.Errorf("Check = %q\n want %q", got, tt.report)
			}
		})
	}
}

func clearDefault(as []Audio) []Audio {
	out := make([]Audio, len(as))
	for i, a := range as {
		a.Default = false
		out[i] = a
	}
	return out
}

func TestHDR10Metadata(t *testing.T) {
	r, err := Prober{}.Probe(ctx, testkit.Media(t, testkit.HEVCHDR10))
	if err != nil {
		t.Fatal(err)
	}
	v := r.Video
	want := &Mastering{
		RedX: "34000/50000", RedY: "16000/50000", GreenX: "13250/50000", GreenY: "34500/50000",
		BlueX: "7500/50000", BlueY: "3000/50000", WhiteX: "15635/50000", WhiteY: "16450/50000",
		MinLuminance: "1/10000", MaxLuminance: "10000000/10000",
	}
	if !reflect.DeepEqual(v.Mastering, want) || !reflect.DeepEqual(v.ContentLight, &ContentLight{MaxCLL: 1000, MaxFALL: 400}) {
		t.Errorf("mastering %+v, content light %+v", v.Mastering, v.ContentLight)
	}
	if v.ColorPrimaries != "bt2020" || v.ColorTransfer != "smpte2084" || v.ColorSpace != "bt2020nc" || v.DolbyVision != nil {
		t.Errorf("colour %+v", v)
	}
}

func TestEmbeddedSubtitles(t *testing.T) {
	r, err := Prober{}.Probe(ctx, testkit.Media(t, testkit.EmbeddedSubs))
	if err != nil {
		t.Fatal(err)
	}
	want := []Subtitle{
		{Index: 0, StreamIndex: 2, Codec: "subrip", Text: true, Language: "en"},
		{Index: 1, StreamIndex: 3, Codec: "subrip", Text: true}, // untagged
	}
	if !reflect.DeepEqual(r.Subtitles, want) {
		t.Errorf("got %+v", r.Subtitles)
	}
}

func TestNotAVideo(t *testing.T) {
	_, err := Prober{}.Probe(ctx, testkit.Media(t, testkit.NotVideo))
	if !errors.Is(err, ErrNotVideo) {
		t.Fatalf("err = %v", err)
	}
	if strings.Count(err.Error(), testkit.NotVideo) != 1 {
		t.Errorf("file named more than once: %v", err)
	}

	if _, err := (Prober{}).Probe(ctx, filepath.Join(t.TempDir(), "missing.mkv")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	if _, err := (Prober{}).Probe(ctx, t.TempDir()); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("directory: %v", err)
	}
	_, err = Prober{Bin: "no-such-ffprobe"}.Probe(ctx, testkit.Media(t, testkit.AV1AAC))
	if err == nil || !strings.Contains(err.Error(), "no-such-ffprobe not found on PATH (install ffmpeg)") {
		t.Errorf("no ffprobe: %v", err)
	}
}

// recorded loads a hand-written ffprobe output for files ffmpeg cannot make.
func recorded(t *testing.T, name string) *Result {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Streams json.RawMessage `json:"streams"`
		Frame   json.RawMessage `json:"frame"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	r, err := parse(f.Streams)
	if err != nil {
		t.Fatal(err)
	}
	if err := parseFrame(f.Frame, &r.Video); err != nil {
		t.Fatal(err)
	}
	r.LastPacketMS = r.DurationMS - 40
	return r
}

func TestDolbyVision(t *testing.T) {
	// Profile 5: no HDR10 base layer. It cannot be kept, so it goes to failed/.
	r := recorded(t, "dv5.json")
	if r.Video.HDR != DolbyVision || !reflect.DeepEqual(r.Video.DolbyVision, &DolbyVisionConfig{Profile: 5, Level: 6}) {
		t.Errorf("dv5: %+v", r.Video)
	}
	rep := Check(r)
	if rep.Fatal != "Dolby Vision profile 5 has no HDR10 base layer to keep" || rep.Compliant() {
		t.Errorf("dv5 report: %+v", rep)
	}

	// Profile 8.1: the HDR10 base layer is kept, with its metadata.
	r = recorded(t, "dv81.json")
	if r.Video.HDR != HDR10 || r.Video.DolbyVision.Profile != 8 || r.Video.DolbyVision.Compatibility != 1 ||
		r.Video.Mastering == nil || r.Video.ContentLight.MaxCLL != 1213 {
		t.Errorf("dv8.1: %+v", r.Video)
	}
	if got := Check(r).String(); got != "video: codec is hevc, not AV1; audio 0: truehd, not AAC; remux: container is matroska, not MP4" {
		t.Errorf("dv8.1 report: %s", got)
	}
	if r.Audio[0].Channels != 8 || r.Audio[0].Title != "Atmos" || r.Audio[0].Language != "en" {
		t.Errorf("dv8.1 audio: %+v", r.Audio)
	}
}

func TestHLG(t *testing.T) {
	r := recorded(t, "hlg.json")
	if r.Video.HDR != HLG || r.Container != "mpegts" {
		t.Errorf("hlg: %+v", r)
	}
	// HLG is kept: only the codec and container need work.
	if got := Check(r).String(); got != "video: codec is hevc, not AV1; remux: container is mpegts, not MP4" {
		t.Errorf("hlg report: %s", got)
	}
}

func TestCoverArtAndImageSubtitles(t *testing.T) {
	r := recorded(t, "cover-art.json")
	if r.Container != "mov" || r.Video.Codec != "av1" || r.Video.Index != 0 || r.Extra != 2 {
		t.Errorf("got %+v", r)
	}
	if want := []Subtitle{{Index: 0, StreamIndex: 4, Codec: "hdmv_pgs_subtitle", Language: "he", Title: "Forced", Forced: true}}; !reflect.DeepEqual(r.Subtitles, want) {
		t.Errorf("subtitles %+v", r.Subtitles)
	}
	want := "remux: container is mov, not MP4, 1 subtitle stream(s) inside (kept as separate files), 2 extra stream(s) (cover art, data, attachments)"
	if got := Check(r).String(); got != want {
		t.Errorf("report %q", got)
	}
}

// TestChapters reads chapters from both fixtures that have them (an MKV's
// own, an MP4's text track), and none from one without.
func TestChapters(t *testing.T) {
	want := []Chapter{{StartMS: 0, EndMS: 1000, Title: "Opening"}, {StartMS: 1000, EndMS: 2000, Title: "The End"}}
	for _, f := range []string{testkit.AV1OpusChapters, testkit.H264Chapters} {
		got, err := Prober{}.Chapters(ctx, testkit.Media(t, f))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %v", f, got, err)
		}
	}
	if got, err := (Prober{}).Chapters(ctx, testkit.Media(t, testkit.H264AAC)); err != nil || got != nil {
		t.Errorf("no chapters: %+v, %v", got, err)
	}
	if _, err := parseChapters([]byte(`{"chapters":[{"start_time":"x","end_time":"1"}]}`)); err == nil {
		t.Error("a bad time was read")
	}
	if got, err := parseChapters([]byte(`{"chapters":[{"start_time":"1.5","end_time":"62.0005"}]}`)); err != nil ||
		!reflect.DeepEqual(got, []Chapter{{StartMS: 1500, EndMS: 62001}}) {
		t.Errorf("untitled chapter: %+v, %v", got, err)
	}
}

func TestTruncatedRule(t *testing.T) {
	tests := []struct {
		duration, last int64
		want           bool
	}{
		{2021, 1958, false},           // the last frame starts one frame before the end
		{2021, 917, true},             // cut in half
		{7_200_000, 7_199_000, false}, // a second short of two hours: fine
		{7_200_000, 7_000_000, true},  // 200 s missing
		{60_000, 59_200, false},       // 0.8 s: under a second
		{30_000, 28_900, true},        // 1.1 s and 3.7%
		{600_000, 598_900, false},     // 1.1 s but 0.2%
	}
	for _, tt := range tests {
		if got := truncated(tt.duration, tt.last); got != tt.want {
			t.Errorf("truncated(%d, %d) = %v", tt.duration, tt.last, got)
		}
	}
}

func TestHelpers(t *testing.T) {
	for in, want := range map[string]struct {
		depth  int
		chroma string
	}{
		"yuv420p": {8, "4:2:0"}, "yuv420p10le": {10, "4:2:0"}, "yuv422p10le": {10, "4:2:2"},
		"yuv444p12le": {12, "4:4:4"}, "yuvj420p": {8, "4:2:0"}, "p010le": {10, "4:2:0"}, "": {0, ""},
	} {
		if d, c := pixFmt(in); d != want.depth || c != want.chroma {
			t.Errorf("pixFmt(%q) = %d, %q", in, d, c)
		}
	}
	for in, want := range map[string]float64{"24000/1001": 23.976, "25/1": 25, "0/0": 0, "30": 30, "": 0} {
		if got := rate(in); got != want {
			t.Errorf("rate(%q) = %v", in, got)
		}
	}
	for _, tt := range []struct{ name, brand, want string }{
		{"matroska,webm", "", "matroska"},
		{"mov,mp4,m4a,3gp,3g2,mj2", "isom", "mp4"},
		{"mov,mp4,m4a,3gp,3g2,mj2", "qt  ", "mov"},
		{"avi", "", "avi"},
	} {
		if got := container(tt.name, tt.brand); got != tt.want {
			t.Errorf("container(%q, %q) = %q", tt.name, tt.brand, got)
		}
	}
	for in, want := range map[string]string{"eng": "en", "heb": "he", "fre": "fr", "en": "en", "und": "", "": "", "xyz": ""} {
		if got := language(map[string]string{"LANGUAGE": in}); got != want {
			t.Errorf("language(%q) = %q", in, got)
		}
	}
}

func box(typ string, size uint32, body int) []byte {
	b := make([]byte, 8+body)
	binary.BigEndian.PutUint32(b, size)
	copy(b[4:], typ)
	return b
}

func TestFaststart(t *testing.T) {
	large := make([]byte, 16+4)
	binary.BigEndian.PutUint32(large, 1)
	copy(large[4:], "free")
	binary.BigEndian.PutUint64(large[8:], 20)

	tests := []struct {
		name  string
		data  [][]byte
		want  bool
		isErr bool
	}{
		{"moov first", [][]byte{box("ftyp", 16, 8), box("moov", 12, 4), box("mdat", 8, 0)}, true, false},
		{"mdat first", [][]byte{box("ftyp", 16, 8), box("mdat", 12, 4), box("moov", 8, 0)}, false, false},
		{"64-bit box before moov", [][]byte{box("ftyp", 8, 0), large, box("moov", 8, 0)}, true, false},
		{"mdat to the end", [][]byte{box("ftyp", 8, 0), box("mdat", 0, 100)}, false, false},
		{"no moov", [][]byte{box("ftyp", 8, 0)}, false, false},
		{"broken box", [][]byte{box("ftyp", 8, 0), box("junk", 3, 0)}, false, true},
	}
	for _, tt := range tests {
		path := filepath.Join(t.TempDir(), "x.mp4")
		var data []byte
		for _, b := range tt.data {
			data = append(data, b...)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := faststart(path)
		if got != tt.want || (err != nil) != tt.isErr {
			t.Errorf("%s: faststart = %v, %v", tt.name, got, err)
		}
	}
}

func TestMeta(t *testing.T) {
	r, err := Prober{}.Probe(ctx, testkit.Media(t, testkit.MultiAudio))
	if err != nil {
		t.Fatal(err)
	}
	got := r.Meta()
	want := meta.Probe{
		Container: "matroska", DurationMS: r.DurationMS, SizeBytes: r.SizeBytes,
		Video: meta.VideoStream{Codec: "h264", Width: 320, Height: 180, BitDepth: 8, HDR: meta.SDR, FPS: 24,
			Profile: "Constrained Baseline", PixFmt: "yuv420p", Chroma: "4:2:0", ColorRange: "tv"},
		Audio: []meta.AudioStream{
			{Index: 0, Codec: "aac", Language: "en", Label: "English 5.1", Channels: 6, Layout: "5.1", SampleRate: 48000},
			{Index: 1, Codec: "ac3", Language: "he", Label: "Hebrew dub", Channels: 2, Layout: "stereo", SampleRate: 48000, BitRate: 96000},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	// What Meta returns is valid in a meta.json.
	m := &meta.Movie{TitleInfo: meta.TitleInfo{ID: "tt0113277"}, Video: &meta.Video{File: "video.mp4", Probe: &got}}
	if err := meta.Validate(m); err != nil {
		t.Error(err)
	}
}

// TestStopped: a probe stopped by its context (Ctrl-C) is not a broken file.
func TestStopped(t *testing.T) {
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	_, err := Prober{}.Probe(stopped, testkit.Media(t, testkit.H264AAC))
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotVideo) {
		t.Errorf("stopped probe: %v", err)
	}
}

func TestFraction(t *testing.T) {
	for in, want := range map[string]float64{"40000000/10000": 4000, "50/10000": 0.005, "1000": 1000, "": 0, "1/0": 0, "N/A": 0} {
		if got := fraction(in); got != want {
			t.Errorf("fraction(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestMetaHDR10: the HDR10 light levels reach meta.json, in nits.
func TestMetaHDR10(t *testing.T) {
	r, err := Prober{}.Probe(ctx, testkit.Media(t, testkit.HEVCHDR10))
	if err != nil {
		t.Fatal(err)
	}
	v := r.Meta().Video
	if v.HDR != meta.HDR10 || v.ColorPrimaries != "bt2020" || v.ColorTransfer != "smpte2084" || v.ColorSpace != "bt2020nc" ||
		v.MasteringMaxNits != 1000 || v.MasteringMinNits != 0.0001 || v.MaxCLL != 1000 || v.MaxFALL != 400 || v.Chroma != "4:2:0" {
		t.Errorf("%+v", v)
	}
}
