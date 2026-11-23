package subconv

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Formats.
const (
	SRT      = "srt"
	ASS      = "ass" // also SSA
	MicroDVD = "microdvd"
	VTT      = "vtt"
)

// Cue is one subtitle. Text is WebVTT cue text: lines separated by "\n",
// with only <i>, <b> and <u> tags and &amp; &lt; &gt; escapes.
type Cue struct {
	Start, End time.Duration
	Text       string
}

var (
	reMicroDVD = regexp.MustCompile(`^\{(\d+)\}\{(\d*)\}(.*)$`)
	// A timing line starts with a time; text like "A --> B" is not one.
	reTiming = regexp.MustCompile(`^\s*(\d[\d:.,]*)\s*-->\s*(\S+)`)
)

// Sniff guesses a subtitle format from its text.
func Sniff(text string) (string, error) {
	t := strings.TrimLeft(text, "\ufeff \t\r\n")
	switch {
	case strings.HasPrefix(t, "WEBVTT"):
		return VTT, nil
	case strings.Contains(t, "[Script Info]") || strings.Contains(t, "[Events]"):
		return ASS, nil
	case reMicroDVD.MatchString(firstLine(t)):
		return MicroDVD, nil
	case strings.Contains(t, "-->"):
		return SRT, nil
	}
	return "", errors.New("not a subtitle format openkino reads (SRT, ASS/SSA, MicroDVD, WebVTT)")
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}

// Parse reads cues from text in the given format. fps is the video's frame
// rate, needed for MicroDVD (whose times are frame numbers) unless the
// file states it. Cues come back sorted by start time.
func Parse(text, format string, fps float64) ([]Cue, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var cues []Cue
	var err error
	switch format {
	case SRT, VTT:
		cues, err = parseBlocks(text, format == VTT)
	case ASS:
		cues, err = parseASS(text)
	case MicroDVD:
		cues, err = parseMicroDVD(text, fps)
	default:
		return nil, fmt.Errorf("unknown subtitle format %q", format)
	}
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(cues, func(a, b Cue) int { return int(a.Start - b.Start) })
	return cues, nil
}

// parseBlocks reads SRT and WebVTT: a timing line "start --> end", then
// text up to a blank line. Cue numbers and ids are ignored, so are
// WebVTT's header, NOTE, STYLE and REGION blocks. A timing line also ends
// the previous cue, for files missing blank lines.
func parseBlocks(text string, vtt bool) ([]Cue, error) {
	var cues []Cue
	var cur *Cue
	var lines []string
	flush := func() {
		if cur != nil {
			cur.Text = strings.Join(lines, "\n")
			if !vtt {
				cur.Text = srtText(cur.Text)
			}
			cues = append(cues, *cur)
		}
		cur, lines = nil, nil
	}
	skipBlock := false
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if m := reTiming.FindStringSubmatch(line); m != nil {
			start, err1 := parseTime(m[1])
			end, err2 := parseTime(m[2])
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("line %d: bad timing %q", i+1, trimmed)
			}
			// With no blank line before it, the line before is the next cue's number.
			if n := len(lines); n > 0 && isNumber(lines[n-1]) {
				lines = lines[:n-1]
			}
			flush()
			cur = &Cue{Start: start, End: end}
			skipBlock = false
			continue
		}
		if trimmed == "" {
			flush()
			skipBlock = false
			continue
		}
		if vtt && cur == nil && (strings.HasPrefix(trimmed, "WEBVTT") || strings.HasPrefix(trimmed, "NOTE") ||
			strings.HasPrefix(trimmed, "STYLE") || strings.HasPrefix(trimmed, "REGION")) {
			skipBlock = true
		}
		if cur == nil || skipBlock {
			continue // a cue number, an id, or a header block
		}
		lines = append(lines, strings.TrimRight(line, " \t"))
	}
	flush()
	return cues, nil
}

func isNumber(s string) bool {
	_, err := strconv.Atoi(strings.TrimSpace(s))
	return err == nil
}

// parseTime reads "01:02:03,456", "1:02:03.456", "02:03.456" (WebVTT) and
// short fractions ("00:00:01,5" is 1.5 s).
func parseTime(s string) (time.Duration, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	whole, frac, _ := strings.Cut(s, ".")
	parts := strings.Split(whole, ":")
	if len(parts) < 2 || len(parts) > 3 || len(frac) > 3 {
		return 0, fmt.Errorf("bad time %q", s)
	}
	var d time.Duration
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("bad time %q", s)
		}
		d = d*60 + time.Duration(n)
	}
	d *= time.Second
	if frac != "" {
		n, err := strconv.Atoi((frac + "00")[:3])
		if err != nil {
			return 0, fmt.Errorf("bad time %q", s)
		}
		d += time.Duration(n) * time.Millisecond
	}
	return d, nil
}

var (
	reHTMLTag   = regexp.MustCompile(`(?i)</?([a-z]+)[^>]*>`)
	reASSInline = regexp.MustCompile(`\{\\[^}]*\}`)
)

// srtText turns SRT text into WebVTT cue text: <i>, <b> and <u> kept,
// other tags (<font>, ASS overrides like {\an8}) dropped, the rest escaped.
func srtText(s string) string {
	s = reASSInline.ReplaceAllString(s, "")
	var b strings.Builder
	last := 0
	for _, m := range reHTMLTag.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(escape(s[last:m[0]]))
		tag := strings.ToLower(s[m[2]:m[3]])
		if tag == "i" || tag == "b" || tag == "u" {
			if strings.HasPrefix(s[m[0]:], "</") {
				b.WriteString("</" + tag + ">")
			} else {
				b.WriteString("<" + tag + ">")
			}
		}
		last = m[1]
	}
	b.WriteString(escape(s[last:]))
	return balance(b.String())
}

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// balance closes tags left open (common in real files) and drops stray
// closing tags, so every cue stands alone.
func balance(s string) string {
	var open []string
	var b strings.Builder
	for i := 0; i < len(s); {
		matched := false
		for _, tag := range []string{"i", "b", "u"} {
			switch {
			case strings.HasPrefix(s[i:], "<"+tag+">"):
				open = append(open, tag)
				b.WriteString("<" + tag + ">")
				i += len(tag) + 2
				matched = true
			case strings.HasPrefix(s[i:], "</"+tag+">"):
				if j := slices.Index(open, tag); j >= 0 {
					open = slices.Delete(open, j, j+1)
					b.WriteString("</" + tag + ">")
				}
				i += len(tag) + 3
				matched = true
			}
			if matched {
				break
			}
		}
		if !matched {
			b.WriteByte(s[i])
			i++
		}
	}
	for _, tag := range slices.Backward(open) {
		b.WriteString("</" + tag + ">")
	}
	return strings.ReplaceAll(b.String(), "<i></i>", "")
}

// parseASS reads the [Events] section of ASS/SSA: Dialogue lines, in the
// field order its Format line gives. Override blocks become <i>/<b>/<u>
// where they say so and are dropped otherwise; \N is a line break.
// Drawings (\p1) are skipped.
func parseASS(text string) ([]Cue, error) {
	var cues []Cue
	inEvents := false
	fields := []string{"layer", "start", "end", "style", "name", "marginl", "marginr", "marginv", "effect", "text"}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inEvents = strings.EqualFold(line, "[Events]")
			continue
		}
		if !inEvents {
			continue
		}
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "format":
			fields = nil
			for _, f := range strings.Split(rest, ",") {
				fields = append(fields, strings.ToLower(strings.TrimSpace(f)))
			}
		case "dialogue":
			values := strings.SplitN(strings.TrimSpace(rest), ",", len(fields))
			if len(values) != len(fields) {
				continue
			}
			get := func(name string) string {
				if i := slices.Index(fields, name); i >= 0 {
					return values[i]
				}
				return ""
			}
			start, err1 := parseTime(get("start"))
			end, err2 := parseTime(get("end"))
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("bad dialogue time in %q", line)
			}
			t, ok := assText(get("text"))
			if !ok {
				continue
			}
			cues = append(cues, Cue{Start: start, End: end, Text: t})
		}
	}
	return cues, nil
}

var reASSBlock = regexp.MustCompile(`\{[^}]*\}`)
var reASSTag = regexp.MustCompile(`\\(i|b|u)(\d)`)

func assText(s string) (string, bool) {
	var b strings.Builder
	last := 0
	for _, m := range reASSBlock.FindAllStringIndex(s, -1) {
		b.WriteString(escape(s[last:m[0]]))
		block := s[m[0]:m[1]]
		if strings.Contains(block, `\p1`) || strings.Contains(block, `\p2`) {
			return "", false // a drawing, not text
		}
		for _, t := range reASSTag.FindAllStringSubmatch(block, -1) {
			if t[2] == "0" {
				b.WriteString("</" + t[1] + ">")
			} else {
				b.WriteString("<" + t[1] + ">")
			}
		}
		last = m[1]
	}
	b.WriteString(escape(s[last:]))
	out := strings.NewReplacer(`\N`, "\n", `\n`, "\n", `\h`, " ").Replace(b.String())
	return balance(out), true
}

// parseMicroDVD reads "{start}{end}text" lines with frame numbers; "|" is a
// line break and {y:i} makes a line italic. A first line "{1}{1}23.976"
// gives the frame rate.
func parseMicroDVD(text string, fps float64) ([]Cue, error) {
	var cues []Cue
	for i, line := range strings.Split(text, "\n") {
		m := reMicroDVD.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		if i == 0 && (m[1] == "0" || m[1] == "1") && (m[2] == "0" || m[2] == "1") {
			if f, err := strconv.ParseFloat(strings.TrimSpace(m[3]), 64); err == nil && f > 0 {
				fps = f
				continue
			}
		}
		if fps <= 0 {
			return nil, errors.New("MicroDVD subtitles count frames: the video's frame rate is needed")
		}
		start, _ := strconv.Atoi(m[1])
		end, err := strconv.Atoi(m[2])
		if err != nil {
			end = start + int(3*fps) // no end: show for 3 seconds
		}
		var lines []string
		for _, l := range strings.Split(m[3], "|") {
			italic := false
			for strings.HasPrefix(l, "{") {
				j := strings.IndexByte(l, '}')
				if j < 0 {
					break
				}
				if strings.EqualFold(l[:j+1], "{y:i}") {
					italic = true
				}
				l = l[j+1:]
			}
			l = escape(l)
			if italic {
				l = "<i>" + l + "</i>"
			}
			lines = append(lines, l)
		}
		cues = append(cues, Cue{Start: frames(start, fps), End: frames(end, fps), Text: strings.Join(lines, "\n")})
	}
	return cues, nil
}

func frames(n int, fps float64) time.Duration {
	return time.Duration(float64(n) / fps * float64(time.Second)).Round(time.Millisecond)
}
