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
	"github.com/doza-daniel/typer/internal/words"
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

	if err := NewGame(term).loop(ctx); err != nil {
		log.Fatal(err)
	}
}

func NewGame(term *terminal.Terminal) *game {
	g := new(game)
	g.buffer = make([]byte, 0)
	g.words = make(map[Loc]*word)
	g.term = term
	g.startedAt = time.Now()
	g.maxPenalty = 5

	g.wordSpawnCadence = time.Second * 2
	g.wordSpawnTicker = time.NewTicker(g.wordSpawnCadence)
	g.speedup = time.Millisecond * 50
	g.speedupInterval = time.Second * 10
	g.lastSpeedup = g.startedAt

	return g
}

type emitter func(event.Event, time.Duration)

func syncEmitter(c chan event.Event) emitter {
	return func(e event.Event, d time.Duration) {
		<-time.After(d)
		c <- e
	}
}

func asyncEmitter(c chan event.Event) emitter {
	return func(e event.Event, d time.Duration) {
		go func() {
			<-time.After(d)
			c <- e
		}()
	}
}

type word struct {
	str     string
	born    time.Time
	ttl     time.Duration
	matched bool
}

type game struct {
	mu sync.RWMutex

	words      map[Loc]*word
	points     int
	penalty    int
	maxPenalty int
	buffer     []byte
	inWord     *Loc

	startedAt time.Time

	term *terminal.Terminal

	wordSpawnTicker  *time.Ticker
	wordSpawnCadence time.Duration
	speedup          time.Duration
	speedupInterval  time.Duration
	lastSpeedup      time.Time
}

func (g *game) loop(ctx context.Context) error {
	events := make(chan event.Event)

	go pulse(syncEmitter(events))
	go keyboardListener(syncEmitter(events))
	go wordSpawner(syncEmitter(events), g.wordSpawnTicker.C)

	lastRender := make(chan struct{})
	render := make(chan struct{})
	defer func() {
		close(render)
		<-lastRender
	}()

	go func() {
		defer close(lastRender)
		for range render {
			g.render()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case ev := <-events:
			if err := g.eventHandler(ev, asyncEmitter(events)); err != nil {
				if errors.Is(err, ErrStop) {
					return nil
				}
				return err
			}
			render <- struct{}{}
		}
	}
}

func (g *game) eventHandler(ev event.Event, emit emitter) error {
	switch ev := ev.(type) {
	case event.KeyPress:
		return g.keyPressHandler(ev, emit)
	case event.WordSpawn:
		return g.wordSpawnHandler(ev, emit)
	case event.WordDespawn:
		return g.wordDespawnHandler(ev, emit)
	case event.GameOver:
		return g.gameOverHandler(ev, emit)
	case event.GameStop:
		return g.stopHandler(ev)
	case event.Pulse:
		return g.pulseHandler(ev)
	default:
		return fmt.Errorf("dunno what this is") // panic?
	}
}

var (
	ErrStop = errors.New("stop game")
)

func (g *game) pulseHandler(event.Pulse) error {
	if time.Since(g.lastSpeedup) < g.speedupInterval {
		return nil
	}

	g.lastSpeedup = time.Now()
	g.wordSpawnCadence -= g.speedup
	g.wordSpawnTicker.Reset(g.wordSpawnCadence)

	return nil
}

func (g *game) stopHandler(event.GameStop) error {
	return ErrStop
}

func (g *game) gameOverHandler(_ event.GameOver, emit emitter) error {
	emit(event.GameStop{}, time.Second*5)
	return nil
}

func (g *game) keyPressHandler(ev event.KeyPress, emit emitter) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	defer func() {
		if len(g.buffer) == 0 {
			g.inWord = nil
			return
		}

		if g.inWord != nil {
			word := g.words[*g.inWord]
			if word.str == string(g.buffer) {
				word.matched = true
				g.buffer = g.buffer[:0]
				g.points++
				emit(event.WordDespawn{Row: (*g.inWord).Row, Col: (*g.inWord).Col}, 0)
				g.inWord = nil
			}
		}
	}()

	if unicode.IsGraphic(rune(ev.Key)) {
		if len(g.buffer) == 0 && unicode.IsSpace(rune(ev.Key)) {
			return nil
		}
		g.buffer = append(g.buffer, ev.Key)
	} else if unicode.IsControl(rune(ev.Key)) {
		switch ev.Key {
		case 3, 4: // ctrl-c, ctrl-d
			emit(event.GameStop{}, 0)
			return nil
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

	if len(g.buffer) == 0 || g.inWord != nil {
		return nil
	}

	for loc, word := range g.words {
		if word.matched {
			continue
		}

		if word.str[0] == g.buffer[0] {
			g.inWord = &loc
			return nil
		}
	}

	return nil
}

func (g *game) wordSpawnHandler(ev event.WordSpawn, emit emitter) error {
	l := Loc{
		Row: 2 + rand.IntN(g.term.Rows),                      // leave first row for stats
		Col: max(1+rand.IntN(g.term.Cols)-len(ev.Word)-4, 0), // todo: remove magic
	}

	w := word{
		str:  ev.Word,
		born: time.Now(),
		ttl:  time.Second * 5,
	}

	g.mu.Lock()
	g.words[l] = &w
	g.mu.Unlock()

	emit(event.WordDespawn{Row: l.Row, Col: l.Col}, w.ttl)

	return nil
}

func (g *game) wordDespawnHandler(ev event.WordDespawn, emit emitter) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := Loc{Row: ev.Row, Col: ev.Col}

	if g.inWord != nil && (*g.inWord) == l {
		g.inWord = nil
	}

	word, exists := g.words[l]
	if !exists {
		return nil
	}
	if !word.matched {
		g.penalty++
		if g.penalty >= g.maxPenalty {
			emit(event.GameOver{}, 0)
		}
	}

	delete(g.words, l)

	if len(g.words) == 0 {
		emit(event.WordSpawn{Word: words.Random()}, time.Millisecond*50)
	}

	return nil
}

func (g *game) render() {
	g.mu.RLock()
	defer g.mu.RUnlock()
	g.term.Clear()

	if g.penalty >= g.maxPenalty {
		over := "game over"
		pointsWon := fmt.Sprintf("points won: %d", g.points)
		g.term.Write(g.term.Rows/2, g.term.Cols/2-len(over)/2, over)
		g.term.Write(g.term.Rows/2+1, g.term.Cols/2-len(pointsWon)/2, pointsWon)
		return
	}

	points := fmt.Sprintf("penalty: <%d / %d>; points: <%d>", g.penalty, g.maxPenalty, g.points)
	g.term.Write(1, g.term.Cols-len(points), points)

	g.term.Write(1, 1, string(g.buffer))

	for loc, word := range g.words {
		var wordColored = word.str

		if word.matched {
			wordColored = terminal.Green(word.str)
		} else if g.inWord != nil && (*g.inWord) == loc {
			green := make([]byte, 0, len(word.str))
			red := make([]byte, 0, len(word.str))
			neutral := make([]byte, 0, len(word.str))

			for i := range word.str {
				if len(red) == 0 && i < len(g.buffer) && word.str[i] == g.buffer[i] {
					green = append(green, word.str[i])
				} else if i < len(g.buffer) {
					red = append(red, word.str[i])
				} else {
					neutral = append(neutral, word.str[i])
				}
			}

			wordColored = terminal.Green(string(green)) + terminal.Red(string(red)) + string(neutral)
		}

		secondsToLive := (word.ttl - time.Since(word.born)).Round(time.Second)
		g.term.Write(loc.Row, loc.Col, fmt.Sprintf("%s (%v)", wordColored, secondsToLive))
	}
}

func keyboardListener(emit emitter) {
	buf := make([]byte, 1)
	for {
		_, err := os.Stdin.Read(buf)
		if err != nil && !errors.Is(err, io.EOF) {
			return
		}
		emit(event.KeyPress{Key: buf[0]}, 0)
	}
}

func wordSpawner(emit emitter, c <-chan time.Time) {
	emit(event.WordSpawn{Word: words.Random()}, 0)
	for range c {
		emit(event.WordSpawn{Word: words.Random()}, 0)
	}
}

func pulse(emit emitter) {
	for range time.Tick(time.Second) {
		emit(event.Pulse{}, 0)
	}
}
