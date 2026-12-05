package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"unicode"
)

type KeyPress struct {
	Key byte
}

func main() {
	ctx, cancel := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM,
	)
	defer cancel()

	term, err := NewTerm()
	if err != nil {
		panic(err)
	}
	if err := term.Start(); err != nil {
		panic(err)
	}
	defer func() {
		if err := term.Stop(); err != nil {
			log.Fatal(err)
		}
	}()

	if err := loop(ctx, term, eventProducer()); err != nil {
		panic(err)
	}
}

func loop(ctx context.Context, term *Term, events <-chan KeyPress) error {
	buffer := make([]byte, 0, 100)
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-events:
			_ = ev
			if !ok {
				return nil
			}
			if unicode.IsGraphic(rune(ev.Key)) {
				buffer = append(buffer, ev.Key)
			} else if unicode.IsControl(rune(ev.Key)) {
				switch ev.Key {
				case 3, 4: // ctrl-c, ctrl-d
					return nil
				case 21: // ctrl-u
					buffer = buffer[:0]
				case 23: // ctrl-w
					inWord := false
					for i, c := range slices.Backward(buffer) {
						if unicode.IsLetter(rune(c)) {
							inWord = true
							if i == 0 {
								buffer = buffer[:0]
								break
							}
						} else if unicode.IsSpace(rune(c)) {
							if inWord {
								buffer = buffer[0 : i+1]
								break
							}
						}
					}
				}

			}
			term.Write(1, 1, fmt.Sprintf("event: %+v", ev))
			term.Write(2, 1, fmt.Sprintf("buffer: %s", buffer))
			term.Render()
		}
	}
}

func eventProducer() <-chan KeyPress {
	c := make(chan KeyPress)
	go func() {
		defer close(c)

		buf := make([]byte, 1)
		for {
			_, err := os.Stdin.Read(buf)
			if err != nil && !errors.Is(err, io.EOF) {
				return
			}
			c <- KeyPress{Key: buf[0]}
		}
	}()
	return c
}
