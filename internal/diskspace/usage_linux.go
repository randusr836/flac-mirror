package diskspace

import "golang.org/x/sys/unix"

func usage(dir string) (free, total uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, 0, err
	}
	// Blocks are counted in fragments where the two sizes differ.
	size := uint64(st.Frsize)
	if size == 0 {
		size = uint64(st.Bsize)
	}
	return st.Bavail * size, st.Blocks * size, nil
}
