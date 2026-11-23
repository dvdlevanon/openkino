package diskspace

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// df reports avail and size in bytes for path.
func df(t *testing.T, path string) (uint64, uint64) {
	t.Helper()
	out, err := exec.Command("df", "-B1", "--output=avail,size", path).Output()
	if err != nil {
		t.Skipf("df: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	f := strings.Fields(lines[len(lines)-1])
	avail, err1 := strconv.ParseUint(f[0], 10, 64)
	size, err2 := strconv.ParseUint(f[1], 10, 64)
	if err1 != nil || err2 != nil {
		t.Fatalf("df output %q", out)
	}
	return avail, size
}

func TestOfMatchesDF(t *testing.T) {
	dir := t.TempDir()
	s, err := Of(dir)
	if err != nil {
		t.Fatal(err)
	}
	avail, size := df(t, dir)
	if s.Total != size {
		t.Errorf("total %d, df says %d", s.Total, size)
	}
	// Other processes write meanwhile: allow 64 MiB of drift.
	if d := int64(s.Free) - int64(avail); d < -64<<20 || d > 64<<20 {
		t.Errorf("free %d, df says %d", s.Free, avail)
	}
	if s.Free == 0 || s.Free > s.Total {
		t.Errorf("space %+v", s)
	}
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	if err := Check(dir, 1); err != nil {
		t.Errorf("Check(1 byte) = %v", err)
	}
	err := Check(dir, 1<<62)
	if !errors.Is(err, ErrNotEnough) || !strings.Contains(err.Error(), "needs 4.0 EiB") {
		t.Errorf("Check(4 EiB) = %v", err)
	}
	if _, err := Of(filepath.Join(dir, "missing")); err == nil {
		t.Error("Of(missing) succeeded")
	}
}

func TestHuman(t *testing.T) {
	for n, want := range map[uint64]string{
		0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 1536: "1.5 KiB",
		5 << 30: "5.0 GiB", 3<<40 + 1<<39: "3.5 TiB",
	} {
		if got := Human(n); got != want {
			t.Errorf("Human(%d) = %q, want %q", n, got, want)
		}
	}
}
