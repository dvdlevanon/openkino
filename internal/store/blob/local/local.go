// Package local implements blob.Store on the local filesystem under the
// drive root. Symlinks are followed, so parts of the library can live on
// other disks.
package local

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/blob"
)

// TrashDir is the trash directory under the root.
const TrashDir = "trash"

// Store is a blob.Store rooted at a directory.
type Store struct {
	root string
	now  func() time.Time
	// rename is os.Rename; tests replace it to simulate other filesystems.
	rename func(oldpath, newpath string) error
}

var _ blob.Store = (*Store)(nil)

// Options for New.
type Options struct {
	// Now returns the current time; nil means time.Now. Trash dates are UTC.
	Now func() time.Time
}

// New returns a store rooted at root.
func New(root string, opts Options) (*Store, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Store{root: abs, now: now, rename: os.Rename}, nil
}

// abs turns a root-relative, slash-separated path into an absolute one.
func (s *Store) abs(rel string) (string, error) {
	if rel == "" || path.IsAbs(rel) || strings.Contains(rel, `\`) {
		return "", fmt.Errorf("%q: %w", rel, blob.ErrBadPath)
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%q: %w", rel, blob.ErrBadPath)
	}
	return filepath.Join(s.root, filepath.FromSlash(clean)), nil
}

// Open opens a file for reading and seeking.
func (s *Store) Open(rel string) (blob.File, error) {
	p, err := s.abs(rel)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if fi.IsDir() {
		f.Close()
		return nil, fmt.Errorf("%s: is a directory", rel)
	}
	return f, nil
}

// Stat describes a file, following symlinks.
func (s *Store) Stat(rel string) (fs.FileInfo, error) {
	p, err := s.abs(rel)
	if err != nil {
		return nil, err
	}
	return os.Stat(p)
}

// Move moves a file or directory within the root without replacing anything.
func (s *Store) Move(src, dst string) error {
	from, err := s.abs(src)
	if err != nil {
		return err
	}
	to, err := s.abs(dst)
	if err != nil {
		return err
	}
	return s.move(from, to)
}

func (s *Store) move(from, to string) error {
	if _, err := os.Lstat(from); err != nil {
		return err
	}
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("move to %s: %w", s.rel(to), blob.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	err := s.rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	// Another filesystem: copy under a temporary name, then rename it into
	// place, then remove the source. A crash leaves the source intact.
	tmp := to + ".openkino-partial"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := copyTree(from, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return fmt.Errorf("copy %s to %s: %w", s.rel(from), s.rel(to), err)
	}
	if err := os.Rename(tmp, to); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	return os.RemoveAll(from)
}

// Trash moves a file or directory into trash/<date>/<its relative path>.
func (s *Store) Trash(rel string) (string, error) {
	from, err := s.abs(rel)
	if err != nil {
		return "", err
	}
	clean := path.Clean(rel)
	if clean == TrashDir || strings.HasPrefix(clean, TrashDir+"/") {
		return "", fmt.Errorf("%s is already in the trash", rel)
	}
	if _, err := os.Lstat(from); err != nil {
		return "", err
	}
	day := s.now().UTC().Format(time.DateOnly)
	base := path.Join(TrashDir, day, clean)
	dst := base
	for i := 1; ; i++ {
		to, err := s.abs(dst)
		if err != nil {
			return "", err
		}
		err = s.move(from, to)
		if err == nil {
			return dst, nil
		}
		if !errors.Is(err, blob.ErrExist) {
			return "", err
		}
		dst = base + "." + strconv.Itoa(i)
	}
}

// Purge deletes trash/<YYYY-MM-DD> directories older than keep. Anything
// else in trash/ is left alone.
func (s *Store) Purge(keep time.Duration) ([]string, error) {
	dir := filepath.Join(s.root, TrashDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cutoff := s.now().UTC().Add(-keep)
	var purged []string
	for _, e := range entries {
		day, err := time.Parse(time.DateOnly, e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		// A day's trash is kept until a full keep period after that day ends.
		if keep > 0 && !day.AddDate(0, 0, 1).Before(cutoff) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return purged, err
		}
		purged = append(purged, path.Join(TrashDir, e.Name()))
	}
	sort.Strings(purged)
	return purged, nil
}

func (s *Store) rel(p string) string {
	if r, err := filepath.Rel(s.root, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

// copyTree copies a file, symlink or directory tree from src to dst,
// keeping modes and modification times, and syncing file contents.
func copyTree(src, dst string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case fi.IsDir():
		if err := os.Mkdir(dst, fi.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		return os.Chtimes(dst, fi.ModTime(), fi.ModTime())
	case fi.Mode().IsRegular():
		return copyFile(src, dst, fi)
	default:
		return fmt.Errorf("%s: cannot copy %v", src, fi.Mode().Type())
	}
}

func copyFile(src, dst string, fi fs.FileInfo) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
	if err != nil {
		return err
	}
	n, err := io.Copy(out, in)
	if err == nil && n != fi.Size() {
		err = fmt.Errorf("copied %d of %d bytes", n, fi.Size())
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Chtimes(dst, fi.ModTime(), fi.ModTime())
}
