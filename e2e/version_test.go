package e2e

import (
	"debug/elf"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	r := openkino(t, t.TempDir(), "version")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if !strings.HasPrefix(r.Stdout, "openkino ") {
		t.Errorf("stdout = %q", r.Stdout)
	}
}

// TestBinaryIsStatic proves the binary needs no dynamic loader and no shared libraries.
func TestBinaryIsStatic(t *testing.T) {
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatalf("open ELF: %v", err)
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			t.Errorf("binary has a PT_INTERP segment (dynamic loader)")
		}
		if p.Type == elf.PT_DYNAMIC {
			t.Errorf("binary has a PT_DYNAMIC segment")
		}
	}
	libs, err := f.ImportedLibraries()
	if err != nil {
		t.Fatalf("imported libraries: %v", err)
	}
	if len(libs) > 0 {
		t.Errorf("binary links shared libraries: %v", libs)
	}
}
