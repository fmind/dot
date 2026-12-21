//go:build unix && !darwin

package doctor

import (
	"golang.org/x/sys/unix"
)

func diskFreeBytes(path string) (uint64, uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	var devStat unix.Stat_t
	if err := unix.Stat(path, &devStat); err != nil {
		return 0, 0, err
	}
	//nolint:unconvert // statfs integer signedness varies across linux/darwin arches
	// #nosec G115 -- block size and free blocks from Statfs are non-negative.
	free := uint64(st.Bavail) * uint64(st.Bsize)
	//nolint:unconvert // dev integer width varies across linux/darwin arches
	return uint64(devStat.Dev), free, nil
}
