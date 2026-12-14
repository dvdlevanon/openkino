package drives

import "syscall"

// writable reports whether this process may create files in dir.
func writable(dir string) bool {
	return syscall.Access(dir, 0x2) == nil // W_OK
}
