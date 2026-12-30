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
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, unix.TIOCPTYGRANT, 0); errno != 0 {
		closeMaster()
		return nil, nil, errno
	}
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, unix.TIOCPTYUNLK, 0); errno != 0 {
		closeMaster()
		return nil, nil, errno
	}
	var name [128]byte
	//nolint:gosec // G103: TIOCPTYGNAME writes the slave device path into the fixed buffer.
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
