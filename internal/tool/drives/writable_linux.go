package drives

import "syscall"

// writable reports whether this process may create files in dir.
func writable(dir string) bool {
	return syscall.Access(dir, 0x2) == nil // W_OK
}

// SameDevice reports whether two paths are on one filesystem (one
// device; a drive mounted twice is one).
func SameDevice(a, b string) bool {
	var sa, sb syscall.Stat_t
	return syscall.Stat(a, &sa) == nil && syscall.Stat(b, &sb) == nil && sa.Dev == sb.Dev
}
