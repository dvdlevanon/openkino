// Package langdetect is the LanguageDetector brain: it tells the language
// of a subtitle's text when the file or stream doesn't say. Text in a
// script used by one main language (Hebrew, Greek, Thai, Korean, …) is
// decided by the script; Arabic and Cyrillic text by the letters that set
// their languages apart; Latin text by its most common short words.
//
// Rules is the first implementation, behind the Detector interface.
package langdetect

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Result is the detector's answer.
type Result struct {
	Language   string // ISO 639-1, "" if unknown
	Confidence float64
	Reason     string
}

// Detector is the LanguageDetector brain.
type Detector interface {
	// Detect reads text (cue text, tags and timings are ignored as noise).
	Detect(text string) Result
}

// Rules detects with fixed rules.
type Rules struct{}

var _ Detector = Rules{}

// minLetters is how much text a confident answer needs.
const minLetters = 20

type script struct {
	name  string
	table *unicode.RangeTable
}

var scripts = []script{
	{"Latin", unicode.Latin}, {"Hebrew", unicode.Hebrew}, {"Arabic", unicode.Arabic},
	{"Cyrillic", unicode.Cyrillic}, {"Greek", unicode.Greek}, {"Thai", unicode.Thai},
	{"Hangul", unicode.Hangul}, {"Hiragana", unicode.Hiragana}, {"Katakana", unicode.Katakana},
	{"Han", unicode.Han}, {"Georgian", unicode.Georgian}, {"Armenian", unicode.Armenian},
	{"Devanagari", unicode.Devanagari},
}

// oneLanguage maps scripts written mainly in one language to it.
var oneLanguage = map[string]string{
	"Hebrew": "he", "Greek": "el", "Thai": "th", "Hangul": "ko", "Georgian": "ka",
	"Armenian": "hy", "Devanagari": "hi",
}

// Detect implements Detector.
func (Rules) Detect(text string) Result {
	counts := map[string]int{}
	letters := 0
	for _, r := range text {
		if !unicode.IsLetter(r) {
			continue
		}
		letters++
		for _, s := range scripts {
			if unicode.Is(s.table, r) {
				counts[s.name]++
				break
			}
		}
	}
	if letters == 0 {
		return Result{Reason: "no letters in the text"}
	}
	// Japanese mixes kana and Han.
	kana := counts["Hiragana"] + counts["Katakana"]
	dominant, n := "", 0
	for _, s := range scripts {
		if counts[s.name] > n {
			dominant, n = s.name, counts[s.name]
		}
	}
	share := float64(n) / float64(letters)
	if kana > 0 && float64(kana+counts["Han"])/float64(letters) > 0.5 {
		dominant, share = "Japanese", float64(kana+counts["Han"])/float64(letters)
	}
	sure := func(base float64) float64 {
		c := min(0.95, base*share)
		if letters < minLetters {
			c = min(c, 0.5)
		}
		return round(c)
	}
	why := func(lang, what string) Result {
		r := Result{Language: lang, Confidence: sure(0.95)}
		r.Reason = fmt.Sprintf("%.0f%% of the letters are %s%s", share*100, dominant, what)
		if letters < minLetters {
			r.Reason += fmt.Sprintf(" (only %d letters)", letters)
		}
		return r
	}

	switch dominant {
	case "Latin":
		return latin(text, letters)
	case "Japanese":
		return why("ja", " or kana")
	case "Han":
		return why("zh", "")
	case "Arabic":
		lang, what := arabic(text, n)
		return why(lang, what)
	case "Cyrillic":
		lang, what := cyrillic(text, n)
		return why(lang, what)
	}
	if lang, ok := oneLanguage[dominant]; ok {
		return why(lang, "")
	}
	return Result{Reason: "the text is in a script with no rule (" + dominant + ")"}
}

// share of runes from set among n letters.
func share(text, set string, n int) float64 {
	c := 0
	for _, r := range text {
		if strings.ContainsRune(set, r) {
			c++
		}
	}
	return float64(c) / float64(max(n, 1))
}

func arabic(text string, n int) (string, string) {
	switch {
	case share(text, "ٹڈڑںےھ", n) > 0.005:
		return "ur", ", with letters only Urdu uses"
	case share(text, "پچژگ", n) > 0.005 || (strings.ContainsRune(text, 'ی') && !strings.ContainsRune(text, 'ي')):
		return "fa", ", with letters only Persian uses"
	}
	return "ar", ""
}

func cyrillic(text string, n int) (string, string) {
	lower := strings.ToLower(text)
	switch {
	case share(lower, "іїєґ", n) > 0.005:
		return "uk", ", with letters only Ukrainian uses"
	case share(lower, "ђјљњћџ", n) > 0.005:
		return "sr", ", with letters only Serbian uses"
	case share(lower, "ыэ", n) == 0 && share(lower, "ъ", n) > 0.01:
		return "bg", ", with Bulgarian's ъ and no ы or э"
	}
	return "ru", ""
}

// stopwords are each Latin-script language's most common short words.
var stopwords = map[string][]string{
	"en": strings.Fields("the and you to of is it that in i what this me my we be for have not are don't i'm it's your with on he do was"),
	"fr": strings.Fields("le la les de des et je tu vous il est pas que qui un une ce ne en du à mais pour moi c'est on nous avec suis"),
	"de": strings.Fields("der die das und ich du nicht ist es sie wir ein eine zu was mit den sich auf ja mir dich mich ihr aber hast bin"),
	"es": strings.Fields("el la de que y en los no es un una por me se lo te mi qué para con las está del al pero sí eso yo"),
	"it": strings.Fields("il di che e la non è un una per mi ti si lo ho sono ma cosa questo mio con del della io gli le sei hai"),
	"pt": strings.Fields("o a de que e não um uma é do da em você eu os as me se para com isso está mas por meu ele ela vai"),
	"nl": strings.Fields("de het een en van ik je niet dat is wat we op te zijn er maar hij met voor die ze mij jij hier ben"),
	"sv": strings.Fields("och det att i en jag är inte du på som för med har vi de han om vad så men mig dig kan var ett"),
	"da": strings.Fields("og det at i en jeg er ikke du på til med har vi de han om hvad så men mig dig kan var et af"),
	"no": strings.Fields("og det at i en jeg er ikke du på til med har vi de han om hva så men meg deg kan var et av"),
	"fi": strings.Fields("ja on ei se että en mitä minä sinä hän me te he olen oli mutta kun niin tämä nyt"),
	"pl": strings.Fields("nie się i w to jest że na z co jak ale ja mi tak do ty mnie czy o go już tu jestem dobrze"),
	"cs": strings.Fields("a se je to na že v ne jsem co jak ale tak mi ty já by jsi tady už být vás ji"),
	"ro": strings.Fields("și de nu să la că în o pe e a ce un mai cu este sunt ești eu tu din pentru"),
	"hu": strings.Fields("a az és hogy nem is ez egy meg de van mi én te már csak mit azt itt nincs"),
	"tr": strings.Fields("bir ve bu ne de da ben sen için çok mi değil var o ama gibi şey evet hayır beni seni"),
	"id": strings.Fields("yang dan di itu ini aku kau tidak ada apa ke dengan untuk saya kamu dia akan sudah"),
}

// latin decides between Latin-script languages by counting their common
// words. Close languages (Danish and Norwegian) can tie; the answer is then
// unsure.
func latin(text string, letters int) Result {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && r != '\'' && r != '’'
	})
	for i, w := range words {
		words[i] = strings.Trim(strings.ReplaceAll(w, "’", "'"), "'")
	}
	type hit struct {
		lang string
		n    int
	}
	var hits []hit
	for lang, list := range stopwords {
		n := 0
		for _, w := range words {
			if slices.Contains(list, w) {
				n++
			}
		}
		hits = append(hits, hit{lang, n})
	}
	slices.SortFunc(hits, func(a, b hit) int {
		if a.n != b.n {
			return b.n - a.n
		}
		return strings.Compare(a.lang, b.lang)
	})
	best, second := hits[0], hits[1]
	if best.n < 2 {
		return Result{Confidence: 0, Reason: "Latin text, but too few common words to tell the language"}
	}
	margin := float64(best.n-second.n) / float64(best.n)
	c := 0.5 + 0.45*margin
	if len(words) < 30 {
		c *= 0.6 + 0.4*float64(len(words))/30
	}
	if letters < minLetters {
		c = min(c, 0.5)
	}
	r := Result{Language: best.lang, Confidence: round(c)}
	r.Reason = fmt.Sprintf("%d of %d words are common %s words", best.n, len(words), best.lang)
	if second.n > 0 {
		r.Reason += fmt.Sprintf(" (next: %s with %d)", second.lang, second.n)
	}
	return r
}

func round(f float64) float64 {
	return float64(int(f*1000+0.5)) / 1000
}
