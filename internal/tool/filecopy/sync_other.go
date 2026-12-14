//go:build !linux

package filecopy

func isNotSupported(error) bool { return true }
