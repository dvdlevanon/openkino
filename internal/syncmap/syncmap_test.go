package syncmap

import (
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/state"
	"github.com/dvdlevanon/openkino/internal/tool/subconv"
)

func ms(n int) time.Duration    { return time.Duration(n) * time.Millisecond }
func s(n float64) time.Duration { return time.Duration(n * float64(time.Second)) }

// sample: +1 s sliding to +3 s between 10 s and 20 s, then holding +3 s
// until a jump to -2 s at 40 s (a scene the subtitle's cut does not have).
var sample = []state.Anchor{
	{At: s(10), Offset: s(1), Mode: state.Slide},
	{At: s(20), Offset: s(3), Mode: state.Hold},
	{At: s(40), Offset: s(-2), Mode: state.Hold},
}

func TestOffset(t *testing.T) {
	tests := []struct {
		at, want time.Duration
	}{
		{0, s(1)},             // before the first anchor: its offset
		{s(10), s(1)},         // at an anchor
		{s(12.5), s(1.5)},     // a quarter of the slide
		{s(15), s(2)},         // half way
		{s(16), ms(2200)},     // 60%
		{ms(19999), ms(3000)}, // rounds to the millisecond
		{s(20), s(3)},
		{s(30), s(3)},      // holding
		{ms(39999), s(3)},  // still holding, just before the jump
		{s(40), s(-2)},     // the jump
		{time.Hour, s(-2)}, // after the last anchor
	}
	for _, tt := range tests {
		if got := Offset(sample, tt.at); got != tt.want {
			t.Errorf("Offset(%v) = %v, want %v", tt.at, got, tt.want)
		}
	}
	if got := Offset(nil, s(5)); got != 0 {
		t.Errorf("no anchors: %v", got)
	}
}

func TestApply(t *testing.T) {
	cues := []subconv.Cue{
		{Start: s(1), End: s(2), Text: "before"},
		{Start: s(15), End: s(16), Text: "sliding"},
		{Start: s(25), End: s(27.5), Text: "holding"},
		{Start: s(38), End: s(41), Text: "across the jump"},
		{Start: s(50), End: s(52), Text: "after"},
	}
	want := []subconv.Cue{
		{Start: s(2), End: s(3), Text: "before"},
		{Start: s(17), End: ms(18200), Text: "sliding"}, // 15+2, 16+2.2: drift stretches the cue
		{Start: s(28), End: s(30.5), Text: "holding"},
		{Start: s(41), End: s(44), Text: "across the jump"}, // 39 would be before its start: keeps its 3 s
		{Start: s(48), End: s(50), Text: "after"},
	}
	got := Apply(sample, cues)
	if len(got) != len(want) {
		t.Fatalf("got %d cues: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cue %d = %v-%v, want %v-%v (%s)", i, got[i].Start, got[i].End, want[i].Start, want[i].End, want[i].Text)
		}
	}
	// The input is not changed.
	if cues[0].Start != s(1) {
		t.Error("Apply changed its input")
	}
}

func TestApplyEdges(t *testing.T) {
	early := []state.Anchor{{At: 0, Offset: s(-2), Mode: state.Hold}}
	got := Apply(early, []subconv.Cue{
		{Start: ms(500), End: s(1), Text: "gone"},     // ends before 0: dropped
		{Start: ms(1500), End: s(3), Text: "clipped"}, // starts before 0: at 0
		{Start: s(10), End: s(11), Text: "fine"},
	})
	if len(got) != 2 || got[0] != (subconv.Cue{Start: 0, End: s(1), Text: "clipped"}) || got[1].Start != s(8) {
		t.Errorf("got %+v", got)
	}

	// A backward jump can put a later cue before an earlier one: sorted.
	jump := []state.Anchor{{At: 0, Offset: 0, Mode: state.Hold}, {At: s(10), Offset: s(-5), Mode: state.Hold}}
	got = Apply(jump, []subconv.Cue{{Start: s(8), End: s(9), Text: "a"}, {Start: s(11), End: s(12), Text: "b"}})
	if got[0].Text != "b" || got[0].Start != s(6) || got[1].Text != "a" {
		t.Errorf("got %+v", got)
	}

	if got := Apply(nil, []subconv.Cue{{Start: s(1), End: s(2), Text: "x"}}); got[0].Start != s(1) || got[0].End != s(2) {
		t.Errorf("no anchors moved a cue: %+v", got)
	}
}

func TestExport(t *testing.T) {
	in := "WEBVTT\n\n00:00:15.000 --> 00:00:16.000\n<i>sliding</i>\n\n00:00:25.000 --> 00:00:27.500\nholding &amp; more\n"
	got, err := Export([]byte(in), sample)
	if err != nil {
		t.Fatal(err)
	}
	want := "WEBVTT\n\n00:00:17.000 --> 00:00:18.200\n<i>sliding</i>\n\n00:00:28.000 --> 00:00:30.500\nholding &amp; more\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// Exporting an empty map leaves the cues as they are.
	again, err := Export([]byte(in), nil)
	if err != nil || string(again) != in {
		t.Errorf("empty map: %q, %v", again, err)
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(sample); err != nil {
		t.Errorf("sample: %v", err)
	}
	bad := []state.Anchor{
		{At: s(-1), Offset: 0, Mode: state.Hold},
		{At: s(5), Offset: 2 * time.Hour, Mode: "jump"},
		{At: s(5), Offset: 0, Mode: state.Slide},
	}
	err := Validate(bad)
	for _, w := range []string{
		"anchor 0: time -1s is before the start",
		`anchor 1: mode "jump" must be "hold" or "slide"`,
		"anchor 1: offset 2h0m0s is more than 1h0m0s",
		"anchor 2: time 5s is not after the previous anchor's 5s",
	} {
		if err == nil || !strings.Contains(err.Error(), w) {
			t.Errorf("Validate: %v; want %q", err, w)
		}
	}
	if _, err := Export([]byte("WEBVTT\n"), bad); err == nil {
		t.Error("Export accepted a bad map")
	}
}
