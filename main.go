package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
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
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-events:
			_ = ev
			if !ok {
				return nil
			}
			term.Write(10, 10, fmt.Sprintf("event: %+v", ev))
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
