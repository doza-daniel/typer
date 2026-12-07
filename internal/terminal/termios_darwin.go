package terminal

import (
	"syscall"
)

const (
	TCSETS = syscall.TIOCSETA
	TCGETS = syscall.TIOCGETA
)

type termios struct {
	Iflag  uint64
	Oflag  uint64
	Cflag  uint64
	Lflag  uint64
	Cc     [20]uint8
	Ispeed uint64
	Ospeed uint64
}

func raw() termios {
	var raw termios
	raw.Iflag &= ^uint64(syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON)
	raw.Oflag &= ^uint64(syscall.OPOST)
	raw.Lflag &= ^uint64(syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN)
	raw.Cflag &= ^uint64(syscall.CSIZE | syscall.PARENB)
	raw.Cflag |= uint64(syscall.CS8)
	raw.Cc[syscall.VMIN] = 1 /* read returns when one char is available.  */
	raw.Cc[syscall.VTIME] = 0
	return raw
}
