package diskspace

import "syscall"

func statfs(path string) (Space, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return Space{}, err
	}
	// Block counts are in fragment-size units (what df uses).
	size := uint64(st.Frsize)
	if size == 0 {
		size = uint64(st.Bsize)
	}
	return Space{Free: st.Bavail * size, Total: st.Blocks * size}, nil
}
