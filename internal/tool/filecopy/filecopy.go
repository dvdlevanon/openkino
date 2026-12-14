// Package filecopy is the FileCopier tool: a file copied (or written) to
// another drive whole or not at all. It goes to a ".part" name, is synced
// to the disk, renamed, and the folder synced, so a USB stick pulled out
// after it returns has the file; a failed or cancelled copy leaves nothing.
package filecopy

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// chunk is how much is copied between checks for cancellation and
// progress reports.
const chunk = 4 << 20

// Copy copies src to dst, which must not exist (fs.ErrExist). progress,
// if set, hears the bytes copied so far after each chunk. It stops with
// ctx's error when ctx is done.
func Copy(ctx context.Context, src, dst string, progress func(done int64)) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return write(ctx, dst, func(out *os.File) error {
		buf := make([]byte, chunk)
		var done int64
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, rerr := io.ReadFull(in, buf)
			if n > 0 {
				if _, err := out.Write(buf[:n]); err != nil {
					return err
				}
				done += int64(n)
				if progress != nil {
					progress(done)
				}
			}
			if rerr == io.EOF || rerr == io.ErrUnexpectedEOF {
				return nil
			}
			if rerr != nil {
				return rerr
			}
		}
	})
}

// WriteFile writes data to dst, which must not exist, the same way.
func WriteFile(ctx context.Context, dst string, data []byte) error {
	return write(ctx, dst, func(out *os.File) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := out.Write(data)
		return err
	})
}

// write fills dst through fill: at dst.part, synced, renamed, the folder
// synced. Any failure removes the part file.
func write(ctx context.Context, dst string, fill func(*os.File) error) (err error) {
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("%s: %w", dst, fs.ErrExist)
	}
	part := dst + ".part"
	out, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			out.Close()
			os.Remove(part)
		}
	}()
	if err := fill(out); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Rename(part, dst); err != nil {
		return err
	}
	return syncDir(filepath.Dir(dst))
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Sync(); err != nil && !isNotSupported(err) {
		return err
	}
	return nil
}
