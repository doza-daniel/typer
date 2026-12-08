package terminal

import "fmt"

func Green(s string) string {
	return fmt.Sprintf("\033[38;5;2m%s\033[0m", s)
}

func Red(s string) string {
	return fmt.Sprintf("\033[38;5;1m%s\033[0m", s)
}
