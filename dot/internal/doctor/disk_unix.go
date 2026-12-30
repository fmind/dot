//go:build unix && !darwin

package doctor

import (
	"golang.org/x/sys/unix"
)

func diskFreeBytes(path string) (dev, free uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	var devStat unix.Stat_t
	if err := unix.Stat(path, &devStat); err != nil {
		return 0, 0, err
	}
	blockSize := st.Frsize
	if blockSize <= 0 {
		blockSize = st.Bsize
	}
	if blockSize > 0 {
		//nolint:unconvert // statfs integer signedness varies across linux/darwin arches
		free = uint64(st.Bavail) * uint64(blockSize)
	}
	//nolint:unconvert // dev integer width varies across linux/darwin arches
	return uint64(devStat.Dev), free, nil
}
