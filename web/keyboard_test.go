package web_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/config"
)

// TestTextFieldsHaveKeyboard: every field a person types into wears
// use:typing, so it has the on-screen keyboard.
func TestTextFieldsHaveKeyboard(t *testing.T) {
	tag := regexp.MustCompile(`(?s)<(input|textarea)\b[^>]*>`)
	kind := regexp.MustCompile(`\btype="(\w+)"`)
	typed := map[string]bool{"": true, "text": true, "search": true, "number": true, "email": true, "url": true, "tel": true, "password": true}
	n := 0
	err := filepath.WalkDir("src", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".svelte") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range tag.FindAllString(string(src), -1) {
			k := ""
			if km := kind.FindStringSubmatch(m); km != nil {
				k = km[1]
			}
			if !strings.HasPrefix(m, "<textarea") && !typed[k] {
				continue
			}
			n++
			if !strings.Contains(m, "use:typing") {
				t.Errorf("%s: %s has no use:typing", path, m)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 5 {
		t.Errorf("found %d text fields; the walk is broken", n)
	}
}

// TestKeyboardLayouts: every interface language openkino ships has a
// keyboard layout.
func TestKeyboardLayouts(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("src", "lib", "keyboard.js"))
	if err != nil {
		t.Fatal(err)
	}
	has := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^  (\w+): \{$`).FindAllStringSubmatch(string(src), -1) {
		has[m[1]] = true
	}
	for _, l := range config.UILangs {
		if !has[l] {
			t.Errorf("no keyboard layout for %q in web/src/lib/keyboard.js", l)
		}
	}
}
