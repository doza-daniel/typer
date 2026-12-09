package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/doza-daniel/typer/internal/game"
	"github.com/doza-daniel/typer/internal/terminal"
)

func main() {
	ctx, cancel := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM,
	)
	defer cancel()

	term, err := terminal.New()
	if err != nil {
		log.Fatal(err)
	}
	if err := term.Start(); err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := term.Stop(); err != nil {
			log.Fatal(err)
		}
	}()

	if err := game.New(term).Loop(ctx); err != nil {
		log.Fatal(err)
	}
}
