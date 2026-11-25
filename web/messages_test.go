package web_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/api"
	"github.com/dvdlevanon/openkino/internal/config"
)

// TestUILangs: the interface languages the config accepts are the ones the
// UI has messages for.
func TestUILangs(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("src", "lib", "messages", "*.js"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		got = append(got, strings.TrimSuffix(filepath.Base(f), ".js"))
	}
	want := slices.Sorted(slices.Values(config.UILangs))
	if !slices.Equal(got, want) {
		t.Errorf("web/src/lib/messages has %v; config.UILangs is %v", got, want)
	}
	if _, err := os.Stat(filepath.Join("src", "lib", "messages", "en.js")); err != nil {
		t.Error(err)
	}
}

// TestThemes: the themes and sizes the server accepts are the ones the UI
// draws.
func TestThemes(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("src", "lib", "themes.js"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range regexp.MustCompile(`\{ id: '(\w+)', color`).FindAllStringSubmatch(string(src), -1) {
		got = append(got, m[1])
	}
	if !slices.Equal(got, api.Themes) {
		t.Errorf("web/src/lib/themes.js has %v; api.Themes is %v", got, api.Themes)
	}
	var sizes []string
	for _, m := range regexp.MustCompile(`\{ id: '(\w+)' \}`).FindAllStringSubmatch(string(src), -1) {
		sizes = append(sizes, m[1])
	}
	if !slices.Equal(sizes, api.UISizes) {
		t.Errorf("web/src/lib/themes.js has sizes %v; api.UISizes is %v", sizes, api.UISizes)
	}
	css, err := os.ReadFile(filepath.Join("src", "app.css"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range api.Themes {
		if !strings.Contains(string(css), "[data-theme='"+id+"']") {
			t.Errorf("app.css has no [data-theme='%s']", id)
		}
	}
}
