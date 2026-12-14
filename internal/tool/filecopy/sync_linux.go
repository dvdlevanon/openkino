package filecopy

import (
	"errors"
	"syscall"
)

// isNotSupported: some filesystems (vfat over FUSE) cannot sync a folder.
func isNotSupported(err error) bool {
	return errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTSUP)
}
