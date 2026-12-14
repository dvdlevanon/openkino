//go:build !linux

package diskspace

import "errors"

func mounts() ([]Filesystem, error) {
	return nil, errors.New("mounts are only read on Linux")
}

func mountOf(string) (Filesystem, error) {
	return Filesystem{}, errors.New("mounts are only read on Linux")
}
