package subconv

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(testkit.Testdata(t, "subs", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

const englishVTT = `WEBVTT

00:00:00.200 --> 00:00:00.900
Don't let yourself get attached
to anything.

00:00:01.000 --> 00:00:01.600
I'm going to the coast.

00:00:01.650 --> 00:00:01.950
Let's go.
`

func TestFixtures(t *testing.T) {
	italic := strings.Replace(englishVTT, "I'm going to the coast.", "<i>I'm going to the coast.</i>", 1)
	tests := []struct {
		file, format, encoding, want string
	}{
		{"en.utf8.srt", SRT, "utf-8", englishVTT},
		{"en.utf8-bom-crlf.srt", SRT, "utf-8", englishVTT},
		{"en.ass", ASS, "utf-8", italic},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			got, err := Convert(Input{Data: fixture(t, tt.file), Languages: []string{"en"}})
			if err != nil {
				t.Fatal(err)
			}
			if string(got.VTT) != tt.want || got.Format != tt.format || got.Encoding != tt.encoding || got.Dropped != 0 {
				t.Errorf("%s %s:\n%s", got.Format, got.Encoding, got.VTT)
			}
		})
	}
}

// TestWindows1255 is the task's "done when": the Hebrew file in
// windows-1255 converts to the same WebVTT as its UTF-8 twin.
func TestWindows1255(t *testing.T) {
	want, err := Convert(Input{Data: fixture(t, "he.utf8.srt"), Languages: []string{"he"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(want.VTT), "אל תיקשר לשום דבר") {
		t.Fatalf("UTF-8 twin:\n%s", want.VTT)
	}
	for _, langs := range [][]string{
		{"he"},       // tagged Hebrew
		{"en", "he"}, // untagged; configured languages with English first
		{"he", "en"},
	} {
		got, err := Convert(Input{Data: fixture(t, "he.cp1255.srt"), Languages: langs})
		if err != nil {
			t.Fatal(err)
		}
		if got.Encoding != "windows-1255" || string(got.VTT) != string(want.VTT) {
			t.Errorf("languages %v: %s\n%s", langs, got.Encoding, got.VTT)
		}
	}
}

func TestDecode(t *testing.T) {
	encode := func(cm *charmap.Charmap, s string) []byte {
		b, err := cm.NewEncoder().Bytes([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	french := "Ça va très bien, merci. Où est le café ? À demain, Hélène."
	russian := "Привет! Как дела? Всё хорошо, спасибо."
	greek := "Καλημέρα, τι κάνεις; Είμαι καλά."
	utf16 := []byte{0xFF, 0xFE}
	for _, r := range "Hi שלום" {
		utf16 = append(utf16, byte(r), byte(r>>8))
	}
	tests := []struct {
		name  string
		data  []byte
		langs []string
		text  string
		enc   string
	}{
		{"french", encode(charmap.Windows1252, french), []string{"fr"}, french, "windows-1252"},
		{"french among hebrew", encode(charmap.Windows1252, french), []string{"he", "fr"}, french, "windows-1252"},
		{"french, no hint", encode(charmap.Windows1252, french), nil, french, "windows-1252"},
		{"russian", encode(charmap.Windows1251, russian), []string{"en", "ru"}, russian, "windows-1251"},
		{"greek", encode(charmap.Windows1253, greek), []string{"el"}, greek, "windows-1253"},
		{"utf-16", utf16, nil, "Hi שלום", "utf-16le"},
		{"utf-8 bom", []byte("\xEF\xBB\xBFשלום"), nil, "שלום", "utf-8"},
	}
	for _, tt := range tests {
		text, enc, err := Decode(tt.data, tt.langs)
		if err != nil || text != tt.text || enc != tt.enc {
			t.Errorf("%s: %q, %s, %v", tt.name, text, enc, err)
		}
	}
	if _, _, err := Decode([]byte("PNG\x00\x01\x02"), nil); !errors.Is(err, ErrBinary) {
		t.Errorf("binary: %v", err)
	}
	if _, _, err := Decode([]byte("\xEF\xBB\xBF\xFF\xFE"), nil); err == nil {
		t.Error("bad UTF-8 after a BOM accepted")
	}
}

func TestParse(t *testing.T) {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	tests := []struct {
		name, format, text string
		fps                float64
		want               []Cue
	}{
		{"srt without blank lines", SRT, "1\n00:00:01,000 --> 00:00:02,000\nOne\n2\n00:00:03,000 --> 00:00:04,000\nTwo\n", 0,
			[]Cue{{ms(1000), ms(2000), "One"}, {ms(3000), ms(4000), "Two"}}},
		{"srt tags", SRT, "1\n00:00:01,000 --> 00:00:02,000\n{\\an8}<font color=\"#ff0\">Top</font> <I>it</I> & <b>bold\n\n", 0,
			[]Cue{{ms(1000), ms(2000), "Top <i>it</i> &amp; <b>bold</b>"}}},
		{"srt odd times and spacing", SRT, "00:00:01.5 --> 0:00:02,25  X1:100 X2:200\n  Hi  \n\n\n00:01:00,000-->00:01:01,000\nThere\n", 0,
			[]Cue{{ms(1500), ms(2250), "  Hi"}, {ms(60000), ms(61000), "There"}}},
		{"srt out of order", SRT, "2\n00:00:05,000 --> 00:00:06,000\nLater\n\n1\n00:00:01,000 --> 00:00:02,000\nEarlier\n", 0,
			[]Cue{{ms(1000), ms(2000), "Earlier"}, {ms(5000), ms(6000), "Later"}}},
		{"vtt", VTT, "WEBVTT - title\nKind: captions\n\nNOTE a comment\nspanning lines\n\nSTYLE\n::cue { color: red }\n\nid-1\n00:01.000 --> 00:02.500 align:start\n<i>Hi</i> &amp; bye\n\n01:00:00.000 --> 01:00:01.000\nLast\n", 0,
			[]Cue{{ms(1000), ms(2500), "<i>Hi</i> &amp; bye"}, {time.Hour, time.Hour + ms(1000), "Last"}}},
		{"ass", ASS, "[Script Info]\nTitle: x\n\n[Events]\nFormat: Layer, Start, End, Style, Text\nComment: 0,0:00:00.00,0:00:01.00,Default,ignored\nDialogue: 0,0:00:01.00,0:00:02.50,Default,Line one\\Nline, two {\\b1}bold{\\b0}\nDialogue: 0,0:00:03.00,0:00:04.00,Default,{\\p1}m 0 0 l 100 0\nDialogue: 0,0:00:05.00,0:00:06.00,Default,{\\pos(10,10)\\i1}Slanted\n", 0,
			[]Cue{{ms(1000), ms(2500), "Line one\nline, two <b>bold</b>"}, {ms(5000), ms(6000), "<i>Slanted</i>"}}},
		{"microdvd", MicroDVD, "{1}{1}25\n{25}{50}Hello|{y:i}world\n{100}{}No end\n", 0,
			[]Cue{{ms(1000), ms(2000), "Hello\n<i>world</i>"}, {ms(4000), ms(7000), "No end"}}},
		{"microdvd with the video's fps", MicroDVD, "{24}{48}Hi\n", 24,
			[]Cue{{ms(1000), ms(2000), "Hi"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.text, tt.format, tt.fps)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %d cues %+v, want %+v", len(got), got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("cue %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}

	if _, err := Parse("{10}{20}Hi\n", MicroDVD, 0); err == nil || !strings.Contains(err.Error(), "frame rate is needed") {
		t.Errorf("microdvd without fps: %v", err)
	}
	if _, err := Parse("00:00:01,000 --> 00:0x:02,000\nHi\n", SRT, 0); err == nil || !strings.Contains(err.Error(), "line 1: bad timing") {
		t.Errorf("bad timing: %v", err)
	}
}

func TestSniff(t *testing.T) {
	for text, want := range map[string]string{
		"\ufeffWEBVTT\n\n":                       VTT,
		"[Script Info]\nScriptType: v4.00+\n":    ASS,
		"{0}{25}Hi\n":                            MicroDVD,
		"1\n00:00:01,000 --> 00:00:02,000\nHi\n": SRT,
	} {
		if got, err := Sniff(text); got != want || err != nil {
			t.Errorf("Sniff(%q) = %q, %v", text, got, err)
		}
	}
	if _, err := Sniff("just some text"); err == nil {
		t.Error("Sniff(text) succeeded")
	}
}

func TestConvertCleansUp(t *testing.T) {
	srt := "1\n00:00:01,000 --> 00:00:02,000\n<i></i>\n\n2\n00:00:05,000 --> 00:00:04,000\nBackwards\n\n3\n00:00:06,000 --> 00:00:07,000\nA --> B\n<i>\n</i>\n\n"
	got, err := Convert(Input{Data: []byte(srt)})
	if err != nil {
		t.Fatal(err)
	}
	want := "WEBVTT\n\n00:00:06.000 --> 00:00:07.000\nA --&gt; B\n"
	if string(got.VTT) != want || got.Dropped != 2 {
		t.Errorf("dropped %d:\n%s", got.Dropped, got.VTT)
	}
	if _, err := Convert(Input{Data: []byte("1\n00:00:01,000 --> 00:00:01,000\nzero length\n")}); !errors.Is(err, ErrNoCues) {
		t.Errorf("no cues: %v", err)
	}
	if _, err := Convert(Input{Data: []byte{0x00, 0x00, 0x01, 0xBA, 0x44}}); err == nil || !strings.Contains(err.Error(), "VobSub") {
		t.Errorf("vobsub: %v", err)
	}
}

func TestTimestamp(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "00:00:00.000", 1234 * time.Millisecond: "00:00:01.234",
		2*time.Hour + 3*time.Minute + 4*time.Second + 5*time.Millisecond: "02:03:04.005", -time.Second: "00:00:00.000",
	} {
		if got := Timestamp(d); got != want {
			t.Errorf("Timestamp(%v) = %s", d, got)
		}
	}
}

func TestWriteSRT(t *testing.T) {
	cues := []Cue{
		{Start: 1500 * time.Millisecond, End: 3 * time.Second, Text: "<i>Tom &amp; Jerry</i>\n1 &lt; 2"},
		{Start: time.Hour + 2*time.Minute, End: time.Hour + 2*time.Minute + 250*time.Millisecond, Text: "שלום"},
	}
	want := "\uFEFF1\r\n00:00:01,500 --> 00:00:03,000\r\n<i>Tom & Jerry</i>\r\n1 < 2\r\n" +
		"\r\n2\r\n01:02:00,000 --> 01:02:00,250\r\nשלום\r\n"
	if got := string(WriteSRT(cues)); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	// Read back as SRT, it is the same cues.
	text, _, err := Decode(WriteSRT(cues), nil)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(text, SRT, 0)
	if err != nil || len(back) != 2 || back[0].Text != cues[0].Text || back[1].Start != cues[1].Start {
		t.Errorf("round trip: %+v %v", back, err)
	}
}
