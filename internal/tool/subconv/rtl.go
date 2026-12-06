package subconv

import (
	"slices"
	"strings"
	"unicode"
)

// Many right-to-left subtitle files (Hebrew, Arabic) are written for
// players that lay every line out left to right: their authors type a
// line's closing punctuation first and its dialogue dash last, so it looks
// right there ("?מה קרה" for "מה קרה?"). Laid out right to left, as it
// should be, the punctuation lands at the start. FixRTL spots such a file
// and moves the punctuation back where it belongs.

// sentenceEnd is what ends a sentence; a file whose right-to-left lines
// mostly start with it, rather than end with it, was written backwards.
const sentenceEnd = ".,!?:…"

// edge is what FixRTL moves from one end of a line to the other. Not ";",
// which ends an escape like "&amp;".
const edge = sentenceEnd + "-–— "

// IsRTL reports whether most of a line's letters are right-to-left ones.
func IsRTL(line string) bool {
	rtl, ltr := 0, 0
	for _, r := range line {
		switch {
		case !unicode.IsLetter(r):
		case unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko):
			rtl++
		default:
			ltr++
		}
	}
	return rtl > ltr
}

// Reversed reports whether the right-to-left lines of cues were written for
// a left-to-right player: more of them start with a sentence's closing
// punctuation than end with it.
func Reversed(cues []Cue) bool {
	starts, ends := 0, 0
	for _, c := range cues {
		for l := range strings.SplitSeq(c.Text, "\n") {
			l = strings.TrimSpace(unescape(stripTags(l)))
			if l == "" || !IsRTL(l) {
				continue
			}
			first := strings.ContainsRune(sentenceEnd, []rune(l)[0])
			last := strings.ContainsRune(sentenceEnd, []rune(l)[len([]rune(l))-1])
			switch {
			case first && !last:
				starts++
			case last && !first:
				ends++
			}
		}
	}
	return starts > ends
}

// FixRTL swaps the punctuation at the two ends of every right-to-left line,
// when the file was written for a left-to-right player. Other files, and
// left-to-right lines, are left as they are.
func FixRTL(cues []Cue) []Cue {
	if !Reversed(cues) {
		return cues
	}
	out := slices.Clone(cues)
	for i, c := range out {
		lines := strings.Split(c.Text, "\n")
		for j, l := range lines {
			if IsRTL(stripTags(l)) {
				lines[j] = swapEdges(l)
			}
		}
		out[i].Text = strings.Join(lines, "\n")
	}
	return out
}

// swapEdges moves a line's leading punctuation to its end and its trailing
// punctuation to its start, each run reversed so it reads the same way.
// Opening tags at the start and closing tags at the end stay in place.
func swapEdges(l string) string {
	open, body, closing := splitTags(l)
	r := []rune(body)
	a := 0
	for a < len(r) && strings.ContainsRune(edge, r[a]) {
		a++
	}
	if a == len(r) {
		return l // punctuation only
	}
	b := len(r)
	for b > a && strings.ContainsRune(edge, r[b-1]) {
		b--
	}
	lead, trail := slices.Clone(r[:a]), slices.Clone(r[b:])
	slices.Reverse(lead)
	slices.Reverse(trail)
	return open + strings.TrimSpace(string(trail)+string(r[a:b])+string(lead)) + closing
}

// splitTags splits "<i>text</i>" into "<i>", "text" and "</i>".
func splitTags(l string) (open, body, closing string) {
	body = l
	for _, t := range []string{"<i>", "<b>", "<u>"} {
		for strings.HasPrefix(body, t) {
			open += t
			body = body[len(t):]
		}
	}
	for {
		before := body
		for _, t := range []string{"</i>", "</b>", "</u>"} {
			if strings.HasSuffix(body, t) {
				closing = t + closing
				body = body[:len(body)-len(t)]
			}
		}
		if body == before {
			return open, body, closing
		}
	}
}

func unescape(s string) string {
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(s)
}
