//go:build darwin

package testkit

import (
	"bytes"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

func openPTY() (master, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	closeMaster := func() { _ = master.Close() }
	fd := master.Fd()
	if err := unix.IoctlSetInt(int(fd), unix.TIOCPTYGRANT, 0); err != nil {
		closeMaster()
		return nil, nil, err
	}
	if err := unix.IoctlSetInt(int(fd), unix.TIOCPTYUNLK, 0); err != nil {
		closeMaster()
		return nil, nil, err
	}
	var name [128]byte
	//nolint:staticcheck // SA1019: x/sys/unix provides no libSystem wrapper for TIOCPTYGNAME.
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		closeMaster()
		return nil, nil, errno
	}
	path := string(name[:])
	if i := bytes.IndexByte(name[:], 0); i >= 0 {
		path = string(name[:i])
	}
	slave, err = os.OpenFile(path, os.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		closeMaster()
		return nil, nil, err
	}
	return master, slave, nil
}
