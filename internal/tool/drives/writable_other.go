//go:build !linux

package drives

import "os"

// writable reports whether dir looks writable (its mode bits).
func writable(dir string) bool {
	fi, err := os.Stat(dir)
	return err == nil && fi.Mode().Perm()&0o200 != 0
}

// SameDevice reports whether two paths are on one filesystem; unknown
// here, so false.
func SameDevice(_, _ string) bool { return false }
