package subconv

import (
	"strings"
	"testing"
	"time"
)

func msDur(n int) time.Duration { return time.Duration(n) * time.Millisecond }

func cuesOf(texts ...string) []Cue {
	var cues []Cue
	for i, t := range texts {
		cues = append(cues, Cue{Start: msDur(i * 1000), End: msDur(i*1000 + 900), Text: t})
	}
	return cues
}

func textsOf(cues []Cue) []string {
	var out []string
	for _, c := range cues {
		out = append(out, c.Text)
	}
	return out
}

func TestIsRTL(t *testing.T) {
	for line, want := range map[string]bool{
		"מה קרה?":              true,
		"Netflix זה כל מה שיש": true,
		"He said שלום.":        false,
		"مرحبا!":               true,
		"...?!":                false,
		"":                     false,
	} {
		if got := IsRTL(line); got != want {
			t.Errorf("IsRTL(%q) = %v", line, got)
		}
	}
}

func TestFixRTL(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{{
		name: "written for a left-to-right player",
		in:   []string{"?מה קרה", ".אני נוסע לחוף\n?אתה בא -", "<i>!בוא נלך</i>", "...ואז", "Hello."},
		want: []string{"מה קרה?", "אני נוסע לחוף.\n- אתה בא?", "<i>בוא נלך!</i>", "ואז...", "Hello."},
	}, {
		name: "already right",
		in:   []string{"מה קרה?", "...ואז הלכנו.", "- אתה בא?\n- כן.", "?!"},
		want: []string{"מה קרה?", "...ואז הלכנו.", "- אתה בא?\n- כן.", "?!"},
	}, {
		name: "both ends of a line",
		in:   []string{".אחת", ".שתיים", ".ואז הלכנו..."},
		want: []string{"אחת.", "שתיים.", "...ואז הלכנו."},
	}, {
		name: "left-to-right file",
		in:   []string{"...and then", "?", "Fine."},
		want: []string{"...and then", "?", "Fine."},
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := textsOf(FixRTL(cuesOf(tt.in...)))
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestConvertFixesRTL(t *testing.T) {
	srt := "1\n00:00:01,000 --> 00:00:02,000\n?מה קרה\n\n2\n00:00:03,000 --> 00:00:04,000\n.כלום -\n"
	got, err := Convert(Input{Data: []byte(srt), Languages: []string{"he"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nמה קרה?\n\n00:00:03.000 --> 00:00:04.000\n- כלום.\n"
	if string(got.VTT) != want {
		t.Errorf("got\n%s", got.VTT)
	}
}
