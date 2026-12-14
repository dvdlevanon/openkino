package web_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/api"
	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/store/state"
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

// TestThemes: the themes and zoom bounds the server accepts are the ones
// the UI draws.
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
	for name, want := range map[string]int{"zoomMin": state.ZoomMin, "zoomMax": state.ZoomMax} {
		if !strings.Contains(string(src), fmt.Sprintf("export const %s = %d;", name, want)) {
			t.Errorf("web/src/lib/themes.js: %s is not %d (state.%s)", name, want, strings.ToUpper(name[:1])+name[1:])
		}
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
