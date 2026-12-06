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

	"github.com/doza-daniel/typer/internal/event"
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

	if err := NewGame(term).gloop(ctx, event.C); err != nil {
		panic(err)
	}
}

func NewGame(term *terminal.Terminal) *game {
	g := new(game)
	g.buffer = make([]byte, 0)
	g.words = make(map[Loc]string)
	g.term = term
	return g
}

type game struct {
	mu    sync.RWMutex
	words map[Loc]string

	buffer []byte

	term *terminal.Terminal
}

func (g *game) gloop(ctx context.Context, events chan event.Event) error {
	render := make(chan struct{})
	defer close(render)

	go keyboardListener(events)
	go wordSpawner(events)

	go func() {
		for range render {
			g.render()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case ev := <-events:
			if err := g.eventHandler(ev); err != nil {
				if errors.Is(err, ErrStop) {
					return nil
				}
				return err
			}
			render <- struct{}{}
		}
	}
}

func (g *game) eventHandler(ev event.Event) error {
	switch ev := ev.(type) {
	case event.KeyPress:
		return g.keyPressed(ev)
	case event.WordSpawn:
		return g.wordSpawn(ev)
	case event.WordDespawn, event.WordChange:
		return nil
	default:
		return fmt.Errorf("dunno what this is") // panic?
	}
}

var ErrStop = errors.New("stop game")

func (g *game) keyPressed(ev event.KeyPress) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if unicode.IsGraphic(rune(ev.Key)) {
		g.buffer = append(g.buffer, ev.Key)
	} else if unicode.IsControl(rune(ev.Key)) {
		switch ev.Key {
		case 3, 4: // ctrl-c, ctrl-d
			return ErrStop
		case 127: // DEL
			g.buffer = g.buffer[:max(0, len(g.buffer)-1)]
		case 21: // ctrl-u
			g.buffer = g.buffer[:0]
		case 23: // ctrl-w
			inWord := false
			for i, c := range slices.Backward(g.buffer) {
				if unicode.IsSpace(rune(c)) {
					if inWord {
						g.buffer = g.buffer[0 : i+1]
						break
					}
				} else {
					inWord = true
					if i == 0 {
						g.buffer = g.buffer[:0]
						break
					}
				}
			}
		}
	}

	return nil
}

func (g *game) wordSpawn(ev event.WordSpawn) error {
	l := Loc{
		Row: 1 + rand.IntN(g.term.Rows),
		Col: 1 + rand.IntN(g.term.Cols),
	}

	timeout := time.Second * 5

	g.mu.Lock()
	g.words[l] = fmt.Sprintf("%s (%v)", ev.Word, timeout.Round(time.Second))
	g.mu.Unlock()

	go func(l Loc, word string) {
		start := time.Now()

		t := time.NewTicker(time.Second)
		defer t.Stop()

		for now := range t.C {
			left := timeout - now.Sub(start)
			g.mu.Lock()
			if left <= 0 {
				delete(g.words, l)
				event.C <- event.WordDespawn{Row: l.Row, Col: l.Col}
			} else {
				g.words[l] = fmt.Sprintf("%s (%v)", word, left.Round(time.Second))
				event.C <- event.WordChange{Row: l.Row, Col: l.Col}
			}
			g.mu.Unlock()
		}
	}(l, ev.Word)

	return nil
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

func keyboardListener(c chan<- event.Event) {
	buf := make([]byte, 1)
	for {
		_, err := os.Stdin.Read(buf)
		if err != nil && !errors.Is(err, io.EOF) {
			return
		}
		c <- event.KeyPress{Key: buf[0]}
	}
}

func wordSpawner(c chan<- event.Event) {
	for range time.Tick(time.Second * 2) {
		c <- event.WordSpawn{Word: "asdf"} //todo: pick real words
	}
}
