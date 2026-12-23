//go:build darwin

package doctor

import "golang.org/x/sys/unix"

func diskFreeBytes(path string) (dev, free uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	var devStat unix.Stat_t
	if err := unix.Stat(path, &devStat); err != nil {
		return 0, 0, err
	}
	if st.Bsize > 0 {
		free = st.Bavail * uint64(st.Bsize)
	}
	//nolint:gosec // G115: darwin dev_t (int32) is a filesystem device identifier widened to uint64.
	return uint64(devStat.Dev), free, nil
}
