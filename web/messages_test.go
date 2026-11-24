package web_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
