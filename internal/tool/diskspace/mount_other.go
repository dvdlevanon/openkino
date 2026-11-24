//go:build !linux

package diskspace

import "errors"

func mountOf(string) (Filesystem, error) {
	return Filesystem{}, errors.New("mounts are only read on Linux")
}
