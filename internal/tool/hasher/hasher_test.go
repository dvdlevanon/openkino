package hasher

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

// Expected values come from an independent implementation of the
// published algorithm (Python, struct '<Q' words).
func TestOSHash(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	pattern := func(n, mod int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(i % mod)
		}
		return b
	}
	tests := []struct {
		name, path, want string
	}{
		{"sample.mp4", testkit.Testdata(t, "media", "sample.mp4"), "d1af78a82e61d18f"},
		{"200 kB pattern", write("p", pattern(200000, 251)), "e19d5212c9812cd6"},
		{"128 KiB of zeros: just the size", write("z", make([]byte, 131072)), "0000000000020000"},
		{"smaller than 64 KiB", write("s", pattern(1000, 7)), "eaeceef0f2f4fad0"},
	}
	for _, tt := range tests {
		got, err := OSHash(tt.path)
		if err != nil || got != tt.want {
			t.Errorf("%s: OSHash = %s, %v; want %s", tt.name, got, err, tt.want)
		}
	}

	if _, err := OSHash(write("empty", nil)); err == nil {
		t.Error("empty file hashed")
	}
	if _, err := OSHash(dir); err == nil {
		t.Error("directory hashed")
	}
	if _, err := OSHash(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Errorf("missing: %v", err)
	}
}

func TestOKID(t *testing.T) {
	id := OKID("d1af78a82e61d18f")
	if id != "ok-d1af78a82e61d18f" || !ids.IsOK(id) || !ids.IsTitle(id) {
		t.Errorf("OKID = %q", id)
	}
}
