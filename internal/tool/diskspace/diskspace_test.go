package diskspace

import (
	"context"
	"errors"
	"os"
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

func TestFilesystemOf(t *testing.T) {
	dir := t.TempDir()
	fs, err := FilesystemOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("findmnt", "-n", "-o", "TARGET,FSTYPE", "--target", dir).Output()
	if err != nil {
		t.Skipf("findmnt: %v", err)
	}
	want := strings.Fields(string(out))
	if fs.MountPoint != want[0] || fs.Type != want[1] || fs.Device == "" || fs.Total == 0 {
		t.Errorf("got %+v, findmnt says %v", fs, want)
	}
}

func TestParseMountinfo(t *testing.T) {
	m, ok := parseMountinfo(`36 35 98:0 /mnt1 /mnt/my\040disk rw,noatime master:1 - ext3 /dev/root rw,errors=continue`)
	if !ok || m.Device != "98:0" || m.MountPoint != "/mnt/my disk" || m.Type != "ext3" || m.Source != "/dev/root" {
		t.Errorf("%+v %v", m, ok)
	}
	if !within("/mnt/my disk/x", "/mnt/my disk") || within("/mnt/my diskette", "/mnt/my disk") || !within("/a", "/") {
		t.Error("within")
	}
}

func TestDirSize(t *testing.T) {
	dir := t.TempDir()
	for name, n := range map[string]int{"a": 10, "sub/b": 5, "sub/deeper/c": 1} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "a"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	u, err := DirSize(context.Background(), dir)
	if err != nil || u.Bytes != 16 || u.Files != 3 {
		t.Errorf("%+v %v", u, err)
	}
	if u, err := DirSize(context.Background(), filepath.Join(dir, "missing")); err != nil || u != (Usage{}) {
		t.Errorf("missing: %+v %v", u, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DirSize(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}
