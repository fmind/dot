//go:build !linux && !darwin

package doctor

func availableMemoryBytes() (uint64, bool) { return 0, false }
