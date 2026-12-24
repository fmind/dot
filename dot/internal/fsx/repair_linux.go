//go:build linux

package fsx

import (
	"strconv"

	"golang.org/x/sys/unix"
)

func repairModeLessFile(dirFD int, name string, expectedMode uint32) string {
	var fd int
	var err error
	if dirFD >= 0 {
		fd, err = unix.Openat(dirFD, name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	} else {
		fd, err = unix.Open(name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	}
	if err != nil {
		return "repair failed: " + err.Error()
	}
	defer func() { _ = unix.Close(fd) }()

	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return "repair failed: " + err.Error()
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return "not a regular file"
	}
	if !IsCurrentUID(st.Uid) {
		return "not owned by current user"
	}
	if err := unix.Chmod("/proc/self/fd/"+strconv.Itoa(fd), expectedMode); err != nil {
		return "repair failed: " + err.Error()
	}
	return ""
}
