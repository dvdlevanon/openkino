package langdetect

import (
	"os"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
	"github.com/dvdlevanon/openkino/internal/tool/subconv"
)

// cueText converts a subtitle fixture and returns only its cue text, as
// subs convert would hand it over.
func cueText(t *testing.T, name string, langs []string) string {
	t.Helper()
	data, err := os.ReadFile(testkit.Testdata(t, "subs", name))
	if err != nil {
		t.Fatal(err)
	}
	r, err := subconv.Convert(subconv.Input{Data: data, Languages: langs})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, c := range r.Cues {
		b.WriteString(c.Text + "\n")
	}
	return b.String()
}

// TestFixtures: untagged files, and the one that is not Unicode, decoded
// with only the configured languages to go on.
func TestFixtures(t *testing.T) {
	config := []string{"en", "he"}
	tests := []struct {
		file, want string
		minConf    float64
	}{
		{"he.utf8.srt", "he", 0.9},
		{"he.cp1255.srt", "he", 0.9},
		{"en.utf8.srt", "en", 0.4},
		{"en.utf8-bom-crlf.srt", "en", 0.4},
		{"en.ass", "en", 0.4},
	}
	for _, tt := range tests {
		got := Rules{}.Detect(cueText(t, tt.file, config))
		if got.Language != tt.want || got.Confidence < tt.minConf || got.Reason == "" {
			t.Errorf("%s: %+v", tt.file, got)
		}
	}
}

func TestLanguages(t *testing.T) {
	tests := []struct {
		lang, text string
	}{
		{"en", "I don't know what you want from me. It's not my fault, and we have to go now."},
		{"fr", "Je ne sais pas ce que tu veux. C'est pas ma faute, et nous devons partir avec lui maintenant."},
		{"de", "Ich weiß nicht, was du willst. Das ist nicht meine Schuld, und wir müssen jetzt mit dir gehen."},
		{"es", "No sé qué quieres de mí. No es mi culpa, y tenemos que irnos con ellos ahora mismo, pero yo me quedo."},
		{"it", "Non so cosa vuoi da me. Non è colpa mia, e io sono stanco, ma questo è il mio posto per sempre."},
		{"pt", "Eu não sei o que você quer de mim. Não é minha culpa, e ele vai embora com ela para casa."},
		{"nl", "Ik weet niet wat je van mij wilt. Het is niet mijn schuld, en we moeten nu gaan met hem."},
		{"sv", "Jag vet inte vad du vill med mig. Det är inte mitt fel, och vi har inte tid för det som han säger."},
		{"pl", "Nie wiem, co ty chcesz ode mnie. To nie jest moja wina, ale już jestem tu i jest dobrze."},
		{"tr", "Ben senin ne istediğini bilmiyorum. Bu benim suçum değil, ama çok şey var ve evet gibi."},
		{"he", "אני לא יודע מה אתה רוצה ממני. זה לא באשמתי, ואנחנו חייבים ללכת עכשיו."},
		{"ar", "لا أعرف ماذا تريد مني. هذا ليس خطئي، ويجب علينا أن نذهب الآن إلى البيت."},
		{"fa", "نمی\u200cدانم از من چه می\u200cخواهی. این تقصیر من نیست، و ما باید الان به خانه برگردیم و چیزی نگوییم."},
		{"ru", "Я не знаю, чего ты от меня хочешь. Это не моя вина, и мы должны уйти сейчас."},
		{"uk", "Я не знаю, чого ти від мене хочеш. Це не моя провина, і ми повинні йти зараз, бо її немає."},
		{"el", "Δεν ξέρω τι θέλεις από μένα. Δεν είναι δικό μου λάθος, και πρέπει να φύγουμε τώρα."},
		{"ja", "あなたが私に何を望んでいるのか分かりません。私のせいではありません。今すぐ行かなければなりません。"},
		{"zh", "我不知道你想要我做什么。这不是我的错，我们现在必须走了。"},
		{"ko", "나는 당신이 나에게 무엇을 원하는지 모르겠어요. 내 잘못이 아니에요. 우리는 지금 가야 해요."},
		{"th", "ฉันไม่รู้ว่าคุณต้องการอะไรจากฉัน มันไม่ใช่ความผิดของฉัน และเราต้องไปเดี๋ยวนี้"},
	}
	for _, tt := range tests {
		got := Rules{}.Detect(tt.text)
		if got.Language != tt.lang || got.Confidence < 0.5 {
			t.Errorf("%s: %+v", tt.lang, got)
		}
	}
}

func TestUnsure(t *testing.T) {
	tests := []struct {
		name, text, lang string
		maxConf          float64
	}{
		{"nothing", "1234 -- !!!", "", 0},
		{"too short", "שלום", "he", 0.5},
		{"latin without common words", "Xylophone quartz jukebox", "", 0},
		// Tags and timings are noise, not words.
		{"mixed with tags", "<i>שלום</i> 00:00:01,000 --> 00:00:02,000 <b>מה שלומך היום חבר יקר</b>", "he", 0.95},
	}
	for _, tt := range tests {
		got := Rules{}.Detect(tt.text)
		if got.Language != tt.lang || got.Confidence > tt.maxConf || got.Reason == "" {
			t.Errorf("%s: %+v", tt.name, got)
		}
	}
}
