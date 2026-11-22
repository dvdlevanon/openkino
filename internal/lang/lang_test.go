package lang

import "testing"

func TestValid(t *testing.T) {
	for code, want := range map[string]bool{
		"he": true, "en": true, "ar": true, "zh": true,
		"": false, "heb": false, "HE": false, "xx": false, "iw": false,
	} {
		if got := Valid(code); got != want {
			t.Errorf("Valid(%q) = %v, want %v", code, got, want)
		}
	}
	if got := Name("he"); got != "Hebrew" {
		t.Errorf("Name(he) = %q", got)
	}
}

func TestFromAlpha3(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"heb", "he", true},
		{"eng", "en", true},
		{"fre", "fr", true}, // bibliographic
		{"fra", "fr", true}, // terminologic
		{"GER", "de", true},
		{"und", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		got, ok := FromAlpha3(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("FromAlpha3(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}
