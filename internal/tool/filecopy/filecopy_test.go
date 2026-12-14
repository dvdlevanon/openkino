package filecopy

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func data(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i * 7)
	}
	return b
}

func TestCopy(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "video.mp4")
	want := data(chunk*2 + 123)
	if err := os.WriteFile(src, want, 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "Heat (1995).mp4")
	var seen []int64
	if err := Copy(context.Background(), src, dst, func(n int64) { seen = append(seen, n) }); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dst)
	if !bytes.Equal(got, want) {
		t.Error("copy differs")
	}
	if len(seen) != 3 || seen[2] != int64(len(want)) {
		t.Errorf("progress: %v", seen)
	}
	if _, err := os.Stat(dst + ".part"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("part file left: %v", err)
	}
	// Never over a file that is there.
	if err := Copy(context.Background(), src, dst, nil); !errors.Is(err, fs.ErrExist) {
		t.Errorf("over an existing file: %v", err)
	}
}

func TestCopyCancelledLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "video.mp4")
	if err := os.WriteFile(src, data(chunk*3), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	dst := filepath.Join(dir, "out.mp4")
	err := Copy(ctx, src, dst, func(int64) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v", err)
	}
	for _, p := range []string{dst, dst + ".part"} {
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s left: %v", p, err)
		}
	}
}

func TestCopyMissingSource(t *testing.T) {
	dir := t.TempDir()
	if err := Copy(context.Background(), filepath.Join(dir, "nope"), filepath.Join(dir, "out"), nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "out.part")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("part file made")
	}
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "Heat (1995).he.srt")
	if err := WriteFile(context.Background(), dst, []byte("1\n")); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "1\n" {
		t.Errorf("got %q", got)
	}
	if err := WriteFile(context.Background(), dst, []byte("2\n")); !errors.Is(err, fs.ErrExist) {
		t.Errorf("over: %v", err)
	}
}
