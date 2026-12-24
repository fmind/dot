//go:build darwin

package fsx

import "golang.org/x/sys/unix"

func repairModeLessFile(dirFD int, name string, expectedMode uint32) string {
	atFD := dirFD
	if atFD < 0 {
		atFD = unix.AT_FDCWD
	}
	var st unix.Stat_t
	if err := unix.Fstatat(atFD, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return "repair failed: " + err.Error()
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return "not a regular file"
	}
	if !IsCurrentUID(st.Uid) {
		return "not owned by current user"
	}
	if err := unix.Fchmodat(atFD, name, expectedMode, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return "repair failed: " + err.Error()
	}
	return ""
}
