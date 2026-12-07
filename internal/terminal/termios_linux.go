package terminal

import "syscall"

const (
	TCSETS = syscall.TCSETS
	TCGETS = syscall.TCGETS
)

type termios struct {
	Iflag  uint32
	Oflag  uint32
	Cflag  uint32
	Lflag  uint32
	Line   uint8
	Cc     [19]uint8
	Ispeed uint32
	Ospeed uint32
}

func raw() termios {
	var raw termios
	raw.Iflag &= ^uint32(syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON)
	raw.Oflag &= ^uint32(syscall.OPOST)
	raw.Lflag &= ^uint32(syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN)
	raw.Cflag &= ^uint32(syscall.CSIZE | syscall.PARENB)
	raw.Cflag |= uint32(syscall.CS8)
	raw.Cc[syscall.VMIN] = 1 /* read returns when one char is available.  */
	raw.Cc[syscall.VTIME] = 0
	return raw
}
