//go:build unix

package fsx

import (
	"os"
	"syscall"
)

// IsOwnedByCurrentUser reports whether info is owned by the current effective UID.
func IsOwnedByCurrentUser(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && uint64(st.Uid) == uint64(os.Getuid()) // #nosec G115 -- uid is non-negative
}
