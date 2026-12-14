package drivecopy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/state"
)

const vtt = "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nשלום\n\n00:00:03.000 --> 00:00:04.000\n<i>Bye</i>\n"

// library makes a video folder with a video and subtitles: two Hebrew,
// one English.
func library(t *testing.T) (dir string, v Video) {
	t.Helper()
	dir = t.TempDir()
	write := func(rel, s string) string {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	video := write("video.MP4", strings.Repeat("v", 1000))
	v = Video{Name: "Heat (1995)", File: video, Size: 1000}
	for _, s := range []struct{ lang, rel string }{{"he", "subs/he.os-1.vtt"}, {"he", "subs/he.os-2.vtt"}, {"en", "subs/en.os-3.vtt"}} {
		v.Subs = append(v.Subs, Sub{Lang: s.lang, Rel: s.rel, File: write(s.rel, vtt)})
	}
	return dir, v
}

func dsts(items []Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Dst)
	}
	return out
}

func TestPlan(t *testing.T) {
	_, v := library(t)
	all := v.Subs
	v.Dir = "Heat (1995)"
	for _, tc := range []struct {
		name string
		subs []Sub
		want []string
	}{
		{"none", nil, []string{"Heat (1995)/Heat (1995).mp4"}},
		// One: named as the video, so players take it by themselves.
		{"one", all[1:2], []string{"Heat (1995)/Heat (1995).mp4", "Heat (1995)/Heat (1995).srt"}},
		{"two languages", []Sub{all[0], all[2]}, []string{"Heat (1995)/Heat (1995).mp4", "Heat (1995)/Heat (1995).he.srt", "Heat (1995)/Heat (1995).en.srt"}},
		{"two of a language", all, []string{"Heat (1995)/Heat (1995).mp4", "Heat (1995)/Heat (1995).he.1.srt", "Heat (1995)/Heat (1995).he.2.srt", "Heat (1995)/Heat (1995).en.srt"}},
	} {
		v.Subs = tc.subs
		if got := dsts(Plan([]Video{v})); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	v.Subs = all[1:2]
	items := Plan([]Video{v})
	if items[1].Sub.Rel != "subs/he.os-2.vtt" || items[0].Sub != nil || items[0].Size != 1000 || items[1].Size == 0 {
		t.Errorf("items: %+v", items)
	}
	// An episode goes in its season's folder.
	v.Dir, v.Name = EpisodeDir("Breaking Bad", 2008, 1), EpisodeName("Breaking Bad", 1, 4, "Cancer Man")
	if got := dsts(Plan([]Video{v})); !slices.Equal(got, []string{
		"Breaking Bad (2008)/Season 01/Breaking Bad S01E04 - Cancer Man.mp4",
		"Breaking Bad (2008)/Season 01/Breaking Bad S01E04 - Cancer Man.srt"}) {
		t.Errorf("episode: %v", got)
	}
}

func TestFits(t *testing.T) {
	big := []Item{{Dst: "Show/Big.mkv", Size: 5e9}, {Dst: "Big.he.srt", Size: 50e3}}
	if err := Fits(big, "vfat", 100e9); !errors.Is(err, ErrTooBig) || !strings.Contains(err.Error(), "Big.mkv is 5.0 GB") {
		t.Errorf("FAT32: %v", err)
	}
	if err := Fits(big, "exfat", 100e9); err != nil {
		t.Errorf("exFAT: %v", err)
	}
	if err := Fits(big, "exfat", 4e9); !errors.Is(err, ErrTooBig) || !strings.Contains(err.Error(), "4.0 GB free") {
		t.Errorf("no room: %v", err)
	}
}

func TestRun(t *testing.T) {
	_, v := library(t)
	v.Subs = []Sub{v.Subs[0], v.Subs[2]}
	// The Hebrew one is a second late from its start: a held -1s.
	v.Subs[0].Anchors = []state.Anchor{{At: 0, Offset: -time.Second, Mode: state.Hold}}
	items := Plan([]Video{v})
	dest := t.TempDir()
	var last Progress
	if err := Run(context.Background(), dest, items, func(p Progress) { last = p }); err != nil {
		t.Fatal(err)
	}
	if last.FilesDone != 3 || last.Done != last.Total || last.Current != "" {
		t.Errorf("progress: %+v", last)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "Heat (1995).mp4")); len(b) != 1000 {
		t.Errorf("video: %d bytes", len(b))
	}
	he, _ := os.ReadFile(filepath.Join(dest, "Heat (1995).he.srt"))
	if want := "\uFEFF1\r\n00:00:00,000 --> 00:00:01,000\r\nשלום\r\n"; !strings.HasPrefix(string(he), want) {
		t.Errorf("Hebrew, synced: %q", he)
	}
	en, _ := os.ReadFile(filepath.Join(dest, "Heat (1995).en.srt"))
	if !strings.Contains(string(en), "00:00:01,000 --> 00:00:02,000") || !strings.Contains(string(en), "<i>Bye</i>") {
		t.Errorf("English: %q", en)
	}

	// Again: what is there is kept.
	if err := Run(context.Background(), dest, items, nil); err != nil {
		t.Errorf("again: %v", err)
	}
	// A different file under the video's name is not overwritten.
	if err := os.WriteFile(filepath.Join(dest, "Heat (1995).mp4"), []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), dest, items, nil); err == nil || !strings.Contains(err.Error(), "differs") {
		t.Errorf("a different file: %v", err)
	}
}

func TestRunCancelled(t *testing.T) {
	_, v := library(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dest := t.TempDir()
	if err := Run(ctx, dest, Plan([]Video{v}), nil); !errors.Is(err, context.Canceled) {
		t.Errorf("err %v", err)
	}
	if left, _ := os.ReadDir(dest); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestNames(t *testing.T) {
	for _, tc := range [][2]string{
		{MovieName("Heat", 1995), "Heat (1995)"},
		{MovieName(`AC/DC: Live? "Yes" <1>|*`, 0), `AC-DC- Live- -Yes- -1---`},
		{MovieName("Se7en...", 0), "Se7en"},
		{MovieName("  ", 0), "Untitled"},
		{MovieName("היט", 1995), "היט (1995)"},
		{EpisodeName("Lost", 2, 3, ""), "Lost S02E03"},
		{EpisodeDir("M*A*S*H", 1972, 10), "M-A-S-H (1972)/Season 10"},
		{Clean("a\tb\x00c"), "a bc"},
	} {
		if tc[0] != tc[1] {
			t.Errorf("got %q, want %q", tc[0], tc[1])
		}
	}
}
