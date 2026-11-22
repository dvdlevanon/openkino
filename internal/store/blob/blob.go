// Package blob defines the BlobStore: the files under the drive root
// (videos, subtitles, images, jobs). It reads them with seeking for serving,
// moves them, and removes them only through trash/. The local filesystem
// implementation lives in blob/local.
package blob

import (
	"errors"
	"io"
	"io/fs"
	"time"
)

// Errors.
var (
	// ErrExist means a move or write would replace an existing file.
	ErrExist = errors.New("destination already exists")
	// ErrBadPath means a path is absolute, empty or leaves the root.
	ErrBadPath = errors.New("path must be relative to the root and stay inside it")
)

// File is an open file: readable, seekable (for HTTP range requests) and
// able to describe itself.
type File interface {
	io.ReadSeekCloser
	Stat() (fs.FileInfo, error)
}

// Reader reads files. Paths are relative to the drive root, slash-separated.
type Reader interface {
	Open(path string) (File, error)
	Stat(path string) (fs.FileInfo, error)
}

// Mover moves files and directories within the root.
type Mover interface {
	// Move moves a file or directory to dst, creating dst's parents. It never
	// replaces an existing dst. Across filesystems it copies, verifies, and
	// only then removes the source.
	Move(src, dst string) error
}

// Trasher removes files and directories, always by way of trash/.
type Trasher interface {
	// Trash moves path into trash/<date>/, keeping its relative path, and
	// returns where it went. A symlink is trashed as a link; its target is
	// never touched.
	Trash(path string) (string, error)
	// Purge deletes trash/<date> directories older than keep (keep 0 empties
	// the trash) and returns what it deleted.
	Purge(keep time.Duration) ([]string, error)
}

// Store is the BlobStore.
type Store interface {
	Reader
	Mover
	Trasher
}
