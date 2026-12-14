// Package subconv is the SubtitleConverter tool: it turns SRT, ASS/SSA,
// MicroDVD and WebVTT files in any common text encoding into UTF-8 WebVTT,
// the one subtitle format in the library.
package subconv

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Input is a subtitle file to convert.
type Input struct {
	Data []byte
	// Format is SRT, ASS, MicroDVD or VTT; "" sniffs it from the text.
	Format string
	// Languages are the likely languages (ISO 639-1), most likely first:
	// the subtitle's tagged language if any, then the configured ones.
	// They decide between legacy encodings (windows-1255, windows-1251, …).
	Languages []string
	// FPS is the video's frame rate, for MicroDVD.
	FPS float64
}

// Result is a converted subtitle.
type Result struct {
	VTT      []byte
	Cues     []Cue
	Format   string // what the input was
	Encoding string // what the input was in, e.g. "windows-1255"
	// Dropped counts cues left out: empty, or ending before they start.
	Dropped int
}

// ErrNoCues means the file holds no usable cues.
var ErrNoCues = errors.New("no subtitles in the file")

// Convert turns a subtitle file into UTF-8 WebVTT.
func Convert(in Input) (Result, error) {
	if isVobSub(in.Data) {
		return Result{}, errors.New("image subtitles (VobSub) cannot become text without OCR")
	}
	text, enc, err := Decode(in.Data, in.Languages)
	if err != nil {
		return Result{}, err
	}
	format := in.Format
	if format == "" {
		if format, err = Sniff(text); err != nil {
			return Result{}, err
		}
	}
	cues, err := Parse(text, format, in.FPS)
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w", format, err)
	}
	kept, dropped := clean(cues)
	if len(kept) == 0 {
		return Result{}, ErrNoCues
	}
	kept = FixRTL(kept)
	return Result{VTT: WriteVTT(kept), Cues: kept, Format: format, Encoding: enc, Dropped: dropped}, nil
}

// clean drops empty lines inside cues (WebVTT ends a cue at a blank line),
// empty cues, and cues that end before they start.
func clean(cues []Cue) ([]Cue, int) {
	var out []Cue
	for _, c := range cues {
		var lines []string
		for _, l := range strings.Split(c.Text, "\n") {
			if strings.TrimSpace(stripTags(l)) != "" {
				lines = append(lines, strings.TrimSpace(l))
			}
		}
		if len(lines) == 0 || c.End <= c.Start {
			continue
		}
		c.Text = strings.Join(lines, "\n")
		out = append(out, c)
	}
	return out, len(cues) - len(out)
}

func stripTags(s string) string {
	return strings.NewReplacer("<i>", "", "</i>", "", "<b>", "", "</b>", "", "<u>", "", "</u>", "").Replace(s)
}

// WriteVTT writes cues as a WebVTT file.
func WriteVTT(cues []Cue) []byte {
	var b bytes.Buffer
	b.WriteString("WEBVTT\n")
	for _, c := range cues {
		fmt.Fprintf(&b, "\n%s --> %s\n%s\n", Timestamp(c.Start), Timestamp(c.End),
			strings.ReplaceAll(c.Text, "-->", "--&gt;"))
	}
	return b.Bytes()
}

// WriteSRT writes cues as an SRT file, for players outside openkino (a TV
// reading a USB stick): numbered cues, comma times, CRLF line ends, <i>,
// <b> and <u> kept, escapes undone, and a UTF-8 byte order mark, which
// many TVs need to read anything but Latin letters.
func WriteSRT(cues []Cue) []byte {
	var b bytes.Buffer
	b.WriteString("\uFEFF")
	for i, c := range cues {
		if i > 0 {
			b.WriteString("\r\n")
		}
		text := strings.ReplaceAll(unescape(c.Text), "\n", "\r\n")
		fmt.Fprintf(&b, "%d\r\n%s --> %s\r\n%s\r\n", i+1,
			strings.Replace(Timestamp(c.Start), ".", ",", 1), strings.Replace(Timestamp(c.End), ".", ",", 1), text)
	}
	return b.Bytes()
}

// Timestamp formats a WebVTT time: 01:02:03.456.
func Timestamp(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	ms := d.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// isVobSub spots the MPEG program stream of a VobSub .sub file.
func isVobSub(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0x00, 0x00, 0x01, 0xBA})
}
