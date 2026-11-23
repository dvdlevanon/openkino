//go:build !linux

package diskspace

import "errors"

func statfs(string) (Space, error) {
	return Space{}, errors.New("disk space is only implemented on Linux")
}
