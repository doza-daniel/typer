package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/doza-daniel/typer/internal/terminal"
)

type Loc struct {
	Row int
	Col int
}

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

	term, err := terminal.New()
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

	if err := NewGame(term).loop(ctx); err != nil {
		panic(err)
	}
}

func NewGame(term *terminal.Terminal) *game {
	g := new(game)
	g.buffer = make([]byte, 0)
	g.words = make(map[Loc]string)
	g.term = term
	g.events = eventProducer()
	return g
}

type game struct {
	mu    sync.RWMutex
	words map[Loc]string

	buffer []byte

	term   *terminal.Terminal
	events <-chan KeyPress
}

func (g *game) loop(ctx context.Context) error {
	render := make(chan struct{})
	defer close(render)

	go func() {
		for range render {
			g.render()
		}
	}()

	t := time.NewTicker(time.Second * 2)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			l := Loc{
				Row: 1 + rand.IntN(g.term.Rows),
				Col: 1 + rand.IntN(g.term.Cols),
			}

			timeout := time.Second * 5

			g.mu.Lock()
			g.words[l] = fmt.Sprintf("word (%v)", timeout.Round(time.Second))
			g.mu.Unlock()

			go func(l Loc) {
				start := time.Now()

				t := time.NewTicker(time.Second)
				defer t.Stop()

				for {
					select {
					case <-ctx.Done():
						return
					case now := <-t.C:
						left := timeout - now.Sub(start)
						g.mu.Lock()
						if left <= 0 {
							delete(g.words, l)
						} else {
							g.words[l] = fmt.Sprintf("word (%v)", left.Round(time.Second))
						}
						g.mu.Unlock()

						render <- struct{}{}
					}
				}
			}(l)
			render <- struct{}{}
		case ev, ok := <-g.events:
			if !ok {
				return nil
			}
			if unicode.IsGraphic(rune(ev.Key)) {
				g.mu.Lock()
				g.buffer = append(g.buffer, ev.Key)
				g.mu.Unlock()
			} else if unicode.IsControl(rune(ev.Key)) {
				switch ev.Key {
				case 3, 4: // ctrl-c, ctrl-d
					return nil
				case 127: // DEL
					g.mu.Lock()
					g.buffer = g.buffer[:max(0, len(g.buffer)-1)]
					g.mu.Unlock()
				case 21: // ctrl-u
					g.mu.Lock()
					g.buffer = g.buffer[:0]
					g.mu.Unlock()
				case 23: // ctrl-w
					inWord := false
					for i, c := range slices.Backward(g.buffer) {
						if unicode.IsSpace(rune(c)) {
							if inWord {
								g.mu.Lock()
								g.buffer = g.buffer[0 : i+1]
								g.mu.Unlock()
								break
							}
						} else {
							inWord = true
							if i == 0 {
								g.mu.Lock()
								g.buffer = g.buffer[:0]
								g.mu.Unlock()
								break
							}
						}
					}
				}
			}
			render <- struct{}{}
		}
	}
}

func (g *game) render() {
	g.mu.RLock()
	defer g.mu.RUnlock()
	g.term.Clear()
	g.term.Write(1, 1, string(g.buffer))
	for loc, word := range g.words {
		g.term.Write(loc.Row, loc.Col, word)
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
