// Package hasher is the Hasher tool: the OpenSubtitles hash of a video
// file, computed in scan on the original source before any re-encode. It
// identifies the source for subtitle matching, and gives a title with no
// IMDb id its ok-<hash> id.
package hasher

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// chunk is how much of each end of the file the hash reads.
const chunk = 64 << 10

// OSHash returns the OpenSubtitles hash of the file at path: the file size
// plus the sum of the first and the last 64 KiB read as little-endian
// 64-bit words, wrapping on overflow, as 16 lower-case hex digits. A file
// shorter than 64 KiB is read whole for both ends.
func OSHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("hash %s: not a regular file", path)
	}
	size := fi.Size()
	if size == 0 {
		return "", fmt.Errorf("hash %s: empty file", path)
	}
	h := uint64(size)
	n := min(size, chunk)
	for _, off := range []int64{0, size - n} {
		buf := make([]byte, n+(8-n%8)%8) // padded with zeros to whole words
		if _, err := f.ReadAt(buf[:n], off); err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("hash %s: %w", path, err)
		}
		for i := 0; i < len(buf); i += 8 {
			h += binary.LittleEndian.Uint64(buf[i:])
		}
	}
	return fmt.Sprintf("%016x", h), nil
}

// OKID is the id of a title with no IMDb id, derived from its source's
// hash, so it never changes and a rebuild gives the same id.
func OKID(oshash string) string { return "ok-" + oshash }
