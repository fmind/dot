//go:build linux

package doctor

import "os"

func availableMemoryBytes() (uint64, bool) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	return ParseMemInfoBytes(data)
}
