package testkit

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestMediaFixtures checks that the generator makes what each fixture claims to be.
func TestMediaFixtures(t *testing.T) {
	tests := []struct {
		name string
		want []string // substrings of ffprobe's compact stream listing
	}{
		{H264AAC, []string{"codec_name=h264", "codec_name=aac|channels=2"}},
		{AV1AAC, []string{"codec_name=av1|pix_fmt=yuv420p10le", "codec_name=aac"}},
		{AV1AACNoFaststart, []string{"codec_name=av1", "codec_name=aac"}},
		{AV1Opus, []string{"codec_name=av1", "codec_name=opus"}},
		{MultiAudio, []string{"codec_name=aac|channels=6", "tag:language=eng", "codec_name=ac3|channels=2", "tag:language=heb", "tag:title=Hebrew dub"}},
		{EmbeddedSubs, []string{"codec_name=subrip", "tag:language=eng"}},
		{HEVCHDR10, []string{"codec_name=hevc|pix_fmt=yuv420p10le", "color_transfer=smpte2084", "color_primaries=bt2020"}},
		{HEVCHLG, []string{"codec_name=hevc|pix_fmt=yuv420p10le", "color_transfer=arib-std-b67"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := exec.Command("ffprobe", "-v", "error",
				"-show_entries", "stream=codec_name,pix_fmt,channels,color_transfer,color_primaries:stream_tags=language,title",
				"-of", "compact", Media(t, tt.name)).CombinedOutput()
			if err != nil {
				t.Fatalf("ffprobe: %v\n%s", err, out)
			}
			for _, w := range tt.want {
				if !strings.Contains(string(out), w) {
					t.Errorf("missing %q in\n%s", w, out)
				}
			}
		})
	}

	t.Run("chapters", func(t *testing.T) {
		for _, n := range []string{AV1OpusChapters, H264Chapters} {
			out, err := exec.Command("ffprobe", "-v", "error", "-show_chapters", "-of", "compact", Media(t, n)).CombinedOutput()
			if err != nil || strings.Count(string(out), "chapter|") != 2 || !strings.Contains(string(out), "tag:title=The End") {
				t.Errorf("%s: %v\n%s", n, err, out)
			}
		}
		out, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_type", "-of", "compact", Media(t, H264Chapters)).CombinedOutput()
		if !strings.Contains(string(out), "codec_type=data") {
			t.Errorf("%s keeps its chapters without a text track:\n%s", H264Chapters, out)
		}
	})

	t.Run("broken files exist", func(t *testing.T) {
		for _, n := range []string{Truncated, NotVideo} {
			if err := exec.Command("ffprobe", "-v", "error", "-show_format", Media(t, n)).Run(); n == NotVideo && err == nil {
				t.Errorf("ffprobe accepted %s", n)
			}
		}
	})
}

func TestFaststart(t *testing.T) {
	// With +faststart the moov atom comes before mdat.
	moovFirst := func(name string) bool {
		data, err := os.ReadFile(Media(t, name))
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Index(data, []byte("moov")) < bytes.Index(data, []byte("mdat"))
	}
	if !moovFirst(AV1AAC) {
		t.Errorf("%s is not faststart", AV1AAC)
	}
	if moovFirst(AV1AACNoFaststart) {
		t.Errorf("%s is faststart", AV1AACNoFaststart)
	}
}

func TestTestdata(t *testing.T) {
	he := Testdata(t, "subs", "he.cp1255.srt")
	data, err := os.ReadFile(he)
	if err != nil {
		t.Fatal(err)
	}
	// windows-1255: Hebrew letters are single bytes 0xE0-0xFA, so no UTF-8 multibyte sequences.
	if bytes.Contains(data, []byte("א")) || !bytes.Contains(data, []byte{0xe0}) {
		t.Errorf("he.cp1255.srt is not windows-1255")
	}
	Testdata(t, "media", "sample.mp4")
}
