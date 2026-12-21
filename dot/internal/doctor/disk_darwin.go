//go:build darwin

package doctor

import "golang.org/x/sys/unix"

func diskFreeBytes(path string) (uint64, uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	var devStat unix.Stat_t
	if err := unix.Stat(path, &devStat); err != nil {
		return 0, 0, err
	}
	free := st.Bavail * uint64(st.Bsize)
	// #nosec G115 -- Darwin dev_t is an opaque 32-bit device identifier.
	return uint64(devStat.Dev), free, nil
}
