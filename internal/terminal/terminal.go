package terminal

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

type Terminal struct {
	Rows     int
	Cols     int
	settings termios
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
		TCSETS,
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
		TCGETS,
		uintptr(unsafe.Pointer(&t.settings)),
	)
	if err != 0 {
		return fmt.Errorf("TCGETS: %w", err)
	}

	// https://github.com/bminor/glibc/blob/04e750e75b73957cf1c791535a3f4319534a52fc/termios/cfmakeraw.c#L22
	var rawMode = raw()
	if _, _, err := syscall.Syscall(
		syscall.SYS_IOCTL,
		os.Stdin.Fd(),
		TCSETS,
		uintptr(unsafe.Pointer(&rawMode)),
	); err != 0 {
		return fmt.Errorf("TCSETS: %w", err)
	}

	return nil
}
