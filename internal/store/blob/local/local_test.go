package local

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/blob"
)

var day = time.Date(2026, 11, 22, 23, 30, 0, 0, time.UTC)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	s, err := New(root, Options{Now: func() time.Time { return day }})
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

func write(t *testing.T, root, rel, content string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

const digits = "0123456789abcdefghijklmnopqrstuvwxyz"

func TestOpenAndSeek(t *testing.T) {
	s, root := newStore(t)
	write(t, root, "library/movies/heat/video.mp4", digits)

	f, err := s.Open("library/movies/heat/video.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Seek(10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := io.ReadFull(f, buf); err != nil || string(buf) != "abcde" {
		t.Errorf("read after seek: %q, %v", buf, err)
	}
	if fi, err := f.Stat(); err != nil || fi.Size() != int64(len(digits)) {
		t.Errorf("stat: %v, %v", fi, err)
	}

	if _, err := s.Open("library/movies/heat"); err == nil {
		t.Errorf("opened a directory")
	}
	if _, err := s.Open("library/missing.mp4"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
}

// TestServeRanges serves a blob the way the server will, with http.ServeContent.
func TestServeRanges(t *testing.T) {
	s, root := newStore(t)
	write(t, root, "library/movies/heat/video.mp4", digits)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, err := s.Open("library/movies/heat/video.mp4")
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		defer f.Close()
		fi, _ := f.Stat()
		http.ServeContent(w, r, "video.mp4", fi.ModTime(), f)
	}))
	defer srv.Close()

	tests := []struct {
		rangeHdr string
		status   int
		body     string
	}{
		{"", http.StatusOK, digits},
		{"bytes=10-14", http.StatusPartialContent, "abcde"},
		{"bytes=-3", http.StatusPartialContent, "xyz"},
		{"bytes=30-", http.StatusPartialContent, "uvwxyz"},
		{"bytes=100-", http.StatusRequestedRangeNotSatisfiable, ""},
	}
	for _, tt := range tests {
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		if tt.rangeHdr != "" {
			req.Header.Set("Range", tt.rangeHdr)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tt.status || (tt.body != "" && string(body) != tt.body) {
			t.Errorf("Range %q: %d %q, want %d %q", tt.rangeHdr, resp.StatusCode, body, tt.status, tt.body)
		}
	}
}

func TestBadPaths(t *testing.T) {
	s, _ := newStore(t)
	for _, p := range []string{"", ".", "..", "../etc/passwd", "a/../../b", "/etc/passwd", `a\b`} {
		if _, err := s.Stat(p); !errors.Is(err, blob.ErrBadPath) {
			t.Errorf("Stat(%q): %v", p, err)
		}
		if err := s.Move(p, "x"); !errors.Is(err, blob.ErrBadPath) {
			t.Errorf("Move(%q): %v", p, err)
		}
		if _, err := s.Trash(p); !errors.Is(err, blob.ErrBadPath) {
			t.Errorf("Trash(%q): %v", p, err)
		}
	}
	// Cleaned paths that stay inside the root are fine.
	if _, err := s.Stat("library/movies/../series"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("inside path rejected: %v", err)
	}
}

func TestMove(t *testing.T) {
	s, root := newStore(t)
	write(t, root, "work/job1/video.mp4", "video")
	write(t, root, "work/job1/subs/he.vtt", "WEBVTT")

	// A directory, into parents that do not exist yet.
	if err := s.Move("work/job1", "library/movies/heat-1995-tt0113277"); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(root, "work/job1")) || read(t, filepath.Join(root, "library/movies/heat-1995-tt0113277/subs/he.vtt")) != "WEBVTT" {
		t.Errorf("directory not moved")
	}

	// Never replaces.
	write(t, root, "raw/other.mkv", "other")
	write(t, root, "raw/keep.mkv", "keep")
	if err := s.Move("raw/other.mkv", "raw/keep.mkv"); !errors.Is(err, blob.ErrExist) {
		t.Errorf("overwrite: %v", err)
	}
	if read(t, filepath.Join(root, "raw/keep.mkv")) != "keep" || read(t, filepath.Join(root, "raw/other.mkv")) != "other" {
		t.Errorf("files changed by a refused move")
	}
	if err := s.Move("raw/missing.mkv", "raw/x.mkv"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing source: %v", err)
	}
}

// crossDevice makes every rename fail as if src and dst were on different filesystems.
func crossDevice(s *Store) {
	s.rename = func(_, _ string) error { return &os.LinkError{Op: "rename", Err: syscall.EXDEV} }
}

func TestMoveAcrossFilesystems(t *testing.T) {
	s, root := newStore(t)
	crossDevice(s)
	src := write(t, root, "work/job1/video.mp4", digits)
	write(t, root, "work/job1/subs/he.vtt", "WEBVTT")
	if err := os.Symlink("video.mp4", filepath.Join(root, "work/job1/link")); err != nil {
		t.Fatal(err)
	}
	mtime := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(src, mtime, mtime); err != nil {
		t.Fatal(err)
	}

	if err := s.Move("work/job1", "library/movies/heat"); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(root, "work/job1")) {
		t.Errorf("source left behind")
	}
	dst := filepath.Join(root, "library/movies/heat")
	if read(t, filepath.Join(dst, "video.mp4")) != digits || read(t, filepath.Join(dst, "subs/he.vtt")) != "WEBVTT" {
		t.Errorf("content differs")
	}
	fi, _ := os.Stat(filepath.Join(dst, "video.mp4"))
	if fi.Mode().Perm() != 0o640 || !fi.ModTime().Equal(mtime) {
		t.Errorf("mode %v, mtime %v not kept", fi.Mode().Perm(), fi.ModTime())
	}
	if target, err := os.Readlink(filepath.Join(dst, "link")); err != nil || target != "video.mp4" {
		t.Errorf("symlink not copied as a link: %q, %v", target, err)
	}
	if exists(dst + ".openkino-partial") {
		t.Errorf("partial copy left behind")
	}
}

func TestMoveAcrossFilesystemsFailureKeepsSource(t *testing.T) {
	s, root := newStore(t)
	crossDevice(s)
	write(t, root, "work/job1/video.mp4", "video")
	if err := syscall.Mkfifo(filepath.Join(root, "work/job1/pipe"), 0o600); err != nil {
		t.Skip("mkfifo:", err)
	}
	err := s.Move("work/job1", "library/movies/heat")
	if err == nil || !strings.Contains(err.Error(), "cannot copy") {
		t.Fatalf("Move: %v", err)
	}
	if read(t, filepath.Join(root, "work/job1/video.mp4")) != "video" {
		t.Errorf("source damaged")
	}
	if exists(filepath.Join(root, "library/movies/heat")) || exists(filepath.Join(root, "library/movies/heat.openkino-partial")) {
		t.Errorf("destination or partial copy left behind")
	}
}

// TestMoveIntoSymlinkedDisk moves into a library directory that is a
// symlink to another filesystem, when one is available (/dev/shm).
func TestMoveIntoSymlinkedDisk(t *testing.T) {
	s, root := newStore(t)
	other, err := os.MkdirTemp("/dev/shm", "openkino-disk-")
	if err != nil {
		t.Skip("no /dev/shm:", err)
	}
	t.Cleanup(func() { os.RemoveAll(other) })
	var a, b syscall.Stat_t
	if syscall.Stat(root, &a) != nil || syscall.Stat(other, &b) != nil || a.Dev == b.Dev {
		t.Skip("/dev/shm is on the same filesystem as the temp dir")
	}
	if err := os.MkdirAll(filepath.Join(root, "library"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(root, "library/movies")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "work/job1/video.mp4", digits)

	if err := s.Move("work/job1", "library/movies/heat"); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(other, "heat/video.mp4")) != digits || exists(filepath.Join(root, "work/job1")) {
		t.Errorf("not moved onto the other filesystem")
	}
	// Reading through the symlink works.
	f, err := s.Open("library/movies/heat/video.mp4")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	// And trashing from it moves the file back to the root's trash.
	got, err := s.Trash("library/movies/heat")
	if err != nil || got != "trash/2026-11-22/library/movies/heat" || exists(filepath.Join(other, "heat")) {
		t.Errorf("trash from other disk: %q, %v", got, err)
	}
}

func TestTrash(t *testing.T) {
	s, root := newStore(t)
	write(t, root, "raw/Heat/heat.mkv", "one")

	got, err := s.Trash("raw/Heat/heat.mkv")
	if err != nil || got != "trash/2026-11-22/raw/Heat/heat.mkv" {
		t.Fatalf("Trash = %q, %v", got, err)
	}
	if exists(filepath.Join(root, "raw/Heat/heat.mkv")) || read(t, filepath.Join(root, got)) != "one" {
		t.Errorf("not moved to trash")
	}

	// The same path again the same day gets a suffix; nothing is overwritten.
	write(t, root, "raw/Heat/heat.mkv", "two")
	write(t, root, "raw/Heat/heat.mkv.1", "unrelated") // must not confuse the suffixing
	got2, err := s.Trash("raw/Heat/heat.mkv")
	if err != nil || got2 != "trash/2026-11-22/raw/Heat/heat.mkv.1" {
		t.Fatalf("second Trash = %q, %v", got2, err)
	}
	if read(t, filepath.Join(root, got)) != "one" || read(t, filepath.Join(root, got2)) != "two" {
		t.Errorf("trash overwritten")
	}

	// Directories. Today's trash already has raw/Heat/ (the files above), so
	// the directory gets a suffix instead of being merged into it.
	if got, err := s.Trash("raw/Heat"); err != nil || got != "trash/2026-11-22/raw/Heat.1" {
		t.Errorf("directory: %q, %v", got, err)
	}
	if read(t, filepath.Join(root, "trash/2026-11-22/raw/Heat.1/heat.mkv.1")) != "unrelated" {
		t.Errorf("directory content not moved")
	}

	// The trash itself cannot be trashed.
	for _, p := range []string{"trash", "trash/2026-11-22"} {
		if _, err := s.Trash(p); err == nil {
			t.Errorf("Trash(%q) succeeded", p)
		}
	}
	if _, err := s.Trash("raw/nothing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

func TestTrashSymlinkKeepsTarget(t *testing.T) {
	s, root := newStore(t)
	target := write(t, root, "elsewhere/movie.mkv", "precious")
	if err := os.MkdirAll(filepath.Join(root, "raw"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "raw/movie.mkv")); err != nil {
		t.Fatal(err)
	}
	got, err := s.Trash("raw/movie.mkv")
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(filepath.Join(root, got))
	if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("trashed entry is not the link: %v, %v", fi, err)
	}
	if read(t, target) != "precious" {
		t.Errorf("symlink target touched")
	}
}

func TestPurge(t *testing.T) {
	s, root := newStore(t)
	for _, d := range []string{"2026-10-01", "2026-10-22", "2026-10-23", "2026-11-22"} {
		write(t, root, "trash/"+d+"/raw/x.mkv", d)
	}
	write(t, root, "trash/notes/readme.txt", "not a date")
	write(t, root, "trash/2026-01-01", "a file, not a directory")

	// day is 2026-11-22 23:30; with 30 days kept, a day's trash goes once
	// 30 days have passed since that day ended: 2026-10-22 and older.
	got, err := s.Purge(30 * 24 * time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"trash/2026-10-01", "trash/2026-10-22"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("purged %v, want %v", got, want)
	}
	for _, kept := range []string{"trash/2026-10-23", "trash/2026-11-22", "trash/notes", "trash/2026-01-01"} {
		if !exists(filepath.Join(root, kept)) {
			t.Errorf("%s was purged", kept)
		}
	}

	// keep 0 (gc --purge --now) empties every dated directory.
	got, err = s.Purge(0)
	if err != nil || !reflect.DeepEqual(got, []string{"trash/2026-10-23", "trash/2026-11-22"}) {
		t.Errorf("purge now: %v, %v", got, err)
	}
	if !exists(filepath.Join(root, "trash/notes/readme.txt")) {
		t.Errorf("non-dated entry purged")
	}

	// No trash directory at all is fine.
	empty, _ := newStore(t)
	if got, err := empty.Purge(0); err != nil || got != nil {
		t.Errorf("no trash: %v, %v", got, err)
	}
}
