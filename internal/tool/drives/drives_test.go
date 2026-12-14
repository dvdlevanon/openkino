package drives

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// tree makes a root holding a drive with folders, a hidden one, a system
// one and a symlink out of the root; and a secret folder outside it.
func tree(t *testing.T) (root, usb, secret string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "media")
	usb = filepath.Join(root, "david", "USB")
	secret = filepath.Join(base, "library")
	for _, d := range []string{filepath.Join(usb, "Movies"), filepath.Join(usb, "b-films"), filepath.Join(usb, ".Trash-1000"),
		filepath.Join(usb, "System Volume Information"), secret} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(secret, filepath.Join(usb, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(usb, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, usb, secret
}

func TestNewSkipsMissingRoots(t *testing.T) {
	root, _, _ := tree(t)
	r := New([]string{root, filepath.Join(root, "nope"), root + "/"})
	if !slices.Equal(r, Roots{root}) {
		t.Errorf("roots: %v", r)
	}
}

func TestResolve(t *testing.T) {
	root, usb, secret := tree(t)
	r := New([]string{root})
	for _, tc := range []struct {
		path, want string
		outside    bool
	}{
		{root, root, false},
		{usb + "/Movies", usb + "/Movies", false},
		{usb + "/Movies/../b-films", usb + "/b-films", false},
		{usb + "/../../..", "", true},
		{usb + "/escape", "", true}, // a symlink out
		{secret, "", true},
		{"relative/USB", "", true},
	} {
		got, err := r.Resolve(tc.path)
		if tc.outside {
			if !errors.Is(err, ErrOutside) {
				t.Errorf("%s: %q %v, want outside", tc.path, got, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%s: %q %v, want %q", tc.path, got, err, tc.want)
		}
	}
}

func TestOpen(t *testing.T) {
	root, usb, _ := tree(t)
	r := New([]string{root})
	f, err := r.Open(usb)
	if err != nil {
		t.Fatal(err)
	}
	// Hidden, system and symlinked folders and files are left out; case
	// does not sort.
	if !slices.Equal(f.Folders, []string{"b-films", "Movies"}) {
		t.Errorf("folders: %v", f.Folders)
	}
	if f.Parent != filepath.Join(root, "david") || !f.Writable || f.Total == 0 {
		t.Errorf("folder: %+v", f)
	}
	top, err := r.Open(root)
	if err != nil || top.Parent != "" {
		t.Errorf("the root has no parent: %+v %v", top, err)
	}
	if _, err := r.Open(usb + "/escape"); !errors.Is(err, ErrOutside) {
		t.Errorf("open through a symlink out: %v", err)
	}
}

func TestMkdir(t *testing.T) {
	root, usb, secret := tree(t)
	r := New([]string{root})
	p, err := r.Mkdir(usb, " For Noa ")
	if err != nil || p != filepath.Join(usb, "For Noa") {
		t.Fatalf("mkdir: %q %v", p, err)
	}
	if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
		t.Errorf("not made: %v", err)
	}
	for _, bad := range []string{"", "..", "a/b", `a\b`} {
		if _, err := r.Mkdir(usb, bad); err == nil {
			t.Errorf("%q: made", bad)
		}
	}
	if _, err := r.Mkdir(secret, "x"); !errors.Is(err, ErrOutside) {
		t.Errorf("outside: %v", err)
	}
	if _, err := r.Mkdir(usb, "Movies"); !errors.Is(err, os.ErrExist) {
		t.Errorf("existing: %v", err)
	}
}

func TestDrivesUnderNoMount(t *testing.T) {
	root, _, _ := tree(t)
	ds, err := New([]string{root}).Drives()
	if err != nil || len(ds) != 0 {
		t.Errorf("a temp folder holds no mounts: %v %v", ds, err)
	}
}

func TestSameDevice(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "a")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "linux" && (!SameDevice(dir, sub) || SameDevice(dir, "/proc")) {
		t.Errorf("SameDevice: %v %v", SameDevice(dir, sub), SameDevice(dir, "/proc"))
	}
	if SameDevice(dir, filepath.Join(dir, "missing")) {
		t.Error("a missing path is on no device")
	}
}
