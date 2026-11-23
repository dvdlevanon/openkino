package subconv

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// charset is a legacy encoding and the scripts its text is written in (nil
// for Latin).
type charset struct {
	enc     encoding.Encoding
	scripts []*unicode.RangeTable
}

var charsets = map[string]charset{
	"windows-1250": {charmap.Windows1250, nil},
	"windows-1251": {charmap.Windows1251, []*unicode.RangeTable{unicode.Cyrillic}},
	"windows-1252": {charmap.Windows1252, nil},
	"windows-1253": {charmap.Windows1253, []*unicode.RangeTable{unicode.Greek}},
	"windows-1254": {charmap.Windows1254, nil},
	"windows-1255": {charmap.Windows1255, []*unicode.RangeTable{unicode.Hebrew}},
	"windows-1256": {charmap.Windows1256, []*unicode.RangeTable{unicode.Arabic}},
	"windows-1257": {charmap.Windows1257, nil},
	"windows-1258": {charmap.Windows1258, nil},
	"windows-874":  {charmap.Windows874, []*unicode.RangeTable{unicode.Thai}},
	"shift_jis":    {japanese.ShiftJIS, []*unicode.RangeTable{unicode.Hiragana, unicode.Katakana, unicode.Han}},
	"gbk":          {simplifiedchinese.GBK, []*unicode.RangeTable{unicode.Han}},
	"big5":         {traditionalchinese.Big5, []*unicode.RangeTable{unicode.Han}},
	"euc-kr":       {korean.EUCKR, []*unicode.RangeTable{unicode.Hangul, unicode.Han}},
}

// legacyCharset is the usual pre-Unicode encoding of subtitles in a
// language (ISO 639-1). Languages not listed use windows-1252.
var legacyCharset = map[string]string{
	"he": "windows-1255", "yi": "windows-1255",
	"ar": "windows-1256", "fa": "windows-1256", "ur": "windows-1256",
	"ru": "windows-1251", "uk": "windows-1251", "bg": "windows-1251", "be": "windows-1251", "mk": "windows-1251", "sr": "windows-1251",
	"el": "windows-1253",
	"tr": "windows-1254", "az": "windows-1254",
	"cs": "windows-1250", "sk": "windows-1250", "pl": "windows-1250", "hu": "windows-1250", "ro": "windows-1250",
	"hr": "windows-1250", "sl": "windows-1250", "bs": "windows-1250", "sq": "windows-1250",
	"et": "windows-1257", "lv": "windows-1257", "lt": "windows-1257",
	"vi": "windows-1258",
	"th": "windows-874",
	"ja": "shift_jis",
	"zh": "gbk",
	"ko": "euc-kr",
}

// ErrBinary means the data is not text at all.
var ErrBinary = errors.New("not a text file")

// Decode turns subtitle bytes into text. UTF-8 (with or without a BOM) and
// UTF-16 with a BOM are recognised as such. Anything else is a legacy
// encoding: each language in langs (most likely first, e.g. the
// subtitle's tagged language, then the configured ones) suggests one, and
// the one whose decoded text looks most like real words in its script wins.
// It returns the text and the encoding's name.
func Decode(data []byte, langs []string) (string, string, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
		if !utf8.Valid(data) {
			return "", "", errors.New("starts like UTF-8 but is not valid UTF-8")
		}
		return string(data), "utf-8", nil
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return decodeUTF16(data[2:], false), "utf-16le", nil
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return decodeUTF16(data[2:], true), "utf-16be", nil
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", "", ErrBinary
	}
	if utf8.Valid(data) {
		return string(data), "utf-8", nil
	}

	var names []string
	for _, l := range langs {
		if n, ok := legacyCharset[l]; ok && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	if !slices.Contains(names, "windows-1252") {
		names = append(names, "windows-1252")
	}
	bestText, bestName, bestScore := "", "", -1.0
	for _, n := range names {
		text, err := charsets[n].enc.NewDecoder().Bytes(data)
		if err != nil {
			continue
		}
		if s := plausibility(string(text), charsets[n].scripts); s > bestScore {
			bestText, bestName, bestScore = string(text), n, s
		}
	}
	if bestName == "" {
		return "", "", errors.New("unknown text encoding")
	}
	return bestText, bestName, nil
}

func decodeUTF16(data []byte, bigEndian bool) string {
	u := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if bigEndian {
			u = append(u, uint16(data[i])<<8|uint16(data[i+1]))
		} else {
			u = append(u, uint16(data[i+1])<<8|uint16(data[i]))
		}
	}
	return string(utf16.Decode(u))
}

// plausibility scores decoded text between 0 and 1 by its words with
// non-ASCII letters. For a script charset (Hebrew, Cyrillic, …) such a word
// is plausible when all its letters are in that script ("cafי" is not). For a
// Latin charset, when accented letters are a minority in the word (as in
// "café" or "für"): the same bytes read as Latin-1 give words made only of
// accented letters ("ùìåí"). Replacement and control characters count
// against it.
func plausibility(text string, scripts []*unicode.RangeTable) float64 {
	good, bad := 0, 0
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) }) {
		ascii, other, inScript := 0, 0, 0
		for _, r := range word {
			switch {
			case r < utf8.RuneSelf:
				ascii++
			default:
				other++
				if scripts != nil && unicode.In(r, scripts...) {
					inScript++
				}
			}
		}
		switch {
		case other == 0:
		case scripts != nil && inScript == other && ascii == 0:
			good++
		case scripts == nil && (ascii >= other || other == 1 && ascii == 0):
			good++
		default:
			bad++
		}
	}
	for _, r := range text {
		if r == utf8.RuneError || (r >= 0x80 && r < 0xA0) {
			bad++
		}
	}
	if good+bad == 0 {
		return 1
	}
	return float64(good) / float64(good+bad)
}
