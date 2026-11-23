package probe

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// faststart reports whether an MP4's moov box (the index) comes before its
// first mdat box (the media data), so playback can start before the whole
// file has arrived. It reads only the top-level box headers.
func faststart(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false, err
	}
	var off int64
	hdr := make([]byte, 16)
	for off < fi.Size() {
		if _, err := f.ReadAt(hdr[:8], off); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return false, err
		}
		size := int64(binary.BigEndian.Uint32(hdr[:4]))
		typ := string(hdr[4:8])
		switch size {
		case 0: // the box runs to the end of the file
			size = fi.Size() - off
		case 1: // a 64-bit size follows the type
			if _, err := f.ReadAt(hdr[8:16], off+8); err != nil {
				return false, fmt.Errorf("reading MP4 box at %d: %w", off, err)
			}
			size = int64(binary.BigEndian.Uint64(hdr[8:16]))
		}
		if size < 8 {
			return false, fmt.Errorf("bad MP4 box %q at offset %d", typ, off)
		}
		switch typ {
		case "moov":
			return true, nil
		case "mdat":
			return false, nil
		}
		off += size
	}
	return false, nil
}
