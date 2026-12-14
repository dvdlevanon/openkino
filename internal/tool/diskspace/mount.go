package diskspace

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
)

// Filesystem is the filesystem holding a path: where it is mounted, what
// it is, and its space.
type Filesystem struct {
	Device     string // "8:2": the same for every path on it
	MountPoint string // "/mnt/media"
	Source     string // "/dev/sda2"; "" if unknown
	Type       string // "btrfs", "ext4"; "" if unknown
	Space
}

// FilesystemOf returns the filesystem holding path.
func FilesystemOf(path string) (Filesystem, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Filesystem{}, err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	sp, err := Of(abs)
	if err != nil {
		return Filesystem{}, err
	}
	f, err := mountOf(abs)
	if err != nil {
		return Filesystem{}, err
	}
	f.Space = sp
	return f, nil
}

// Mounts lists the mounted filesystems, without their space.
func Mounts() ([]Filesystem, error) { return mounts() }

// Usage is how much a directory holds.
type Usage struct {
	Bytes int64 // the sum of its files' sizes
	Files int
}

// DirSize adds up the files under dir (symlinks are not followed). A
// missing dir holds nothing. It stops with ctx's error when ctx is done.
func DirSize(ctx context.Context, dir string) (Usage, error) {
	var u Usage
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // gone meanwhile
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		u.Bytes += fi.Size()
		u.Files++
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return Usage{}, nil
	}
	return u, err
}
