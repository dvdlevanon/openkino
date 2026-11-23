// Package diskspace is the DiskSpace tool: how much room is left on the
// filesystem holding a path, checked before each job's encode.
package diskspace

import (
	"errors"
	"fmt"
)

// Space is a filesystem's size and the room left for openkino (blocks
// reserved for root are not counted as free).
type Space struct {
	Free  uint64
	Total uint64
}

// ErrNotEnough means a filesystem has less room than a job needs.
var ErrNotEnough = errors.New("not enough free disk space")

// Of returns the space of the filesystem holding path.
func Of(path string) (Space, error) {
	s, err := statfs(path)
	if err != nil {
		return Space{}, fmt.Errorf("disk space of %s: %w", path, err)
	}
	return s, nil
}

// Check fails with ErrNotEnough when the filesystem holding path has less
// than need bytes free.
func Check(path string, need uint64) error {
	s, err := Of(path)
	if err != nil {
		return err
	}
	if s.Free < need {
		return fmt.Errorf("%s needs %s, but only %s is free: %w", path, Human(need), Human(s.Free), ErrNotEnough)
	}
	return nil
}

// Human formats a byte count with binary units: "1.5 GiB".
func Human(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit && exp < 5; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
