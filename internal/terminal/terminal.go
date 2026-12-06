package terminal

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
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

type Terminal struct {
	Rows     int
	Cols     int
	settings *termios
}

func New() (*Terminal, error) {
	var winsize struct {
		rows uint16
		cols uint16
		_    uint32 //padding, unused
	}
	_, _, err := syscall.Syscall(
		syscall.SYS_IOCTL,
		os.Stdout.Fd(),
		syscall.TIOCGWINSZ,
		uintptr(unsafe.Pointer(&winsize)),
	)
	if err != 0 {
		return nil, fmt.Errorf("ioctl: %w", err)
	}
	return &Terminal{
		Rows: int(winsize.rows),
		Cols: int(winsize.cols),
	}, nil
}

func (t *Terminal) String() string {
	return fmt.Sprintf("Term{rows: %d, cols: %d}", t.Rows, t.Cols)
}

func (t *Terminal) Start() error {
	t.Clear()
	t.hideCursor()
	if err := t.setRawMode(); err != nil {
		return fmt.Errorf("set raw mode: %w", err)
	}
	return nil
}

func (t *Terminal) Stop() error {
	t.Clear()
	t.showCursor()
	if err := t.resetSettings(); err != nil {
		return fmt.Errorf("reset settings: %w", err)
	}
	return nil
}

func (t *Terminal) Write(row, col int, str string) {
	fmt.Printf("\033[%d;%dH%s", row, col, str)
}

func (*Terminal) Clear() {
	fmt.Print("\033[2J")
}

func (*Terminal) hideCursor() {
	fmt.Printf("\033[?25l")
}

func (*Terminal) showCursor() {
	fmt.Printf("\033[1;1H\033[?25h")
}

func (t *Terminal) resetSettings() error {
	_, _, err := syscall.Syscall(
		syscall.SYS_IOCTL,
		os.Stdin.Fd(),
		syscall.TCSETS,
		uintptr(unsafe.Pointer(&t.settings)),
	)
	if err != 0 {
		return fmt.Errorf("TCSETS: %w", err)
	}
	return nil
}

func (t *Terminal) setRawMode() error {
	// save current settings
	_, _, err := syscall.Syscall(
		syscall.SYS_IOCTL,
		os.Stdin.Fd(),
		syscall.TCGETS,
		uintptr(unsafe.Pointer(&t.settings)),
	)
	if err != 0 {
		return fmt.Errorf("TCGETS: %w", err)
	}

	// https://github.com/bminor/glibc/blob/04e750e75b73957cf1c791535a3f4319534a52fc/termios/cfmakeraw.c#L22
	var tios termios
	tios.Iflag &= ^uint32(syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON)
	tios.Oflag &= ^uint32(syscall.OPOST)
	tios.Lflag &= ^uint32(syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN)
	tios.Cflag &= ^uint32(syscall.CSIZE | syscall.PARENB)
	tios.Cflag |= uint32(syscall.CS8)
	tios.Cc[syscall.VMIN] = 1 /* read returns when one char is available.  */
	tios.Cc[syscall.VTIME] = 0

	if _, _, err := syscall.Syscall(
		syscall.SYS_IOCTL,
		os.Stdin.Fd(),
		syscall.TCSETS,
		uintptr(unsafe.Pointer(&tios)),
	); err != 0 {
		return fmt.Errorf("TCSETS: %w", err)
	}

	return nil
}
