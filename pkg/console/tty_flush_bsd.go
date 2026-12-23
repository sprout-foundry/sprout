//go:build (darwin || freebsd || netbsd || openbsd || dragonfly) && !js

package console

import "golang.org/x/sys/unix"

// fread is the BSD FREAD flag; tcflush(TCIFLUSH) is TIOCFLUSH with it.
const fread = 0x1

func flushTTYInput(fd int) error {
	return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, fread)
}
