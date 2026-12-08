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

	if err := NewGame(term, make(chan event.Event)).gloop(ctx); err != nil {
		panic(err)
	}
}

func NewGame(term *terminal.Terminal, events chan event.Event) *game {
	g := new(game)
	g.buffer = make([]byte, 0)
	g.words = make(map[Loc]*word)
	g.term = term
	g.startedAt = time.Now()
	g.maxPenalty = 5

	g.emit = func(ev event.Event, after time.Duration) {
		go func() {
			<-time.After(after)
			events <- ev
		}()
	}

	g.emitSync = func(ev event.Event) {
		events <- ev
	}

	g.events = func() <-chan event.Event {
		return events
	}

	return g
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

	emitSync func(event.Event)
	emit     func(event.Event, time.Duration)
	events   func() <-chan event.Event
}

func (g *game) gloop(ctx context.Context) error {
	go g.pulse()
	go g.keyboardListener()
	go g.wordSpawner()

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
		case ev := <-g.events():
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
		return g.keyPressHandler(ev)
	case event.WordSpawn:
		return g.wordSpawnHandler(ev)
	case event.WordDespawn:
		return g.wordDespawnHandler(ev)
	case event.GameOver:
		return g.gameOverHandler(ev)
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
	return nil
}

func (g *game) stopHandler(event.GameStop) error {
	return ErrStop
}

func (g *game) gameOverHandler(event.GameOver) error {
	g.emit(event.GameStop{}, time.Second*5)
	return nil
}

func (g *game) keyPressHandler(ev event.KeyPress) error {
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
				g.emit(event.WordDespawn{Row: (*g.inWord).Row, Col: (*g.inWord).Col}, 0)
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
			g.emit(event.GameStop{}, 0)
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

func (g *game) wordSpawnHandler(ev event.WordSpawn) error {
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

	g.emit(event.WordDespawn{Row: l.Row, Col: l.Col}, w.ttl)

	return nil
}

func (g *game) wordDespawnHandler(ev event.WordDespawn) error {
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
			g.emit(event.GameOver{}, 0)
		}
	}
	delete(g.words, l)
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
		secondsToLive := (word.ttl - time.Since(word.born)).Round(time.Second)
		var str string
		if word.matched {
			str = fmt.Sprintf("\033[38;5;2m%s\033[0m (%v)", word.str, secondsToLive)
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

			str = fmt.Sprintf("\033[38;5;2m%s\033[0m\033[38;5;1m%s\033[0m%s (%v)", string(green), string(red), string(neutral), secondsToLive)
		} else {
			str = fmt.Sprintf("%s (%v)", word.str, secondsToLive)
		}
		g.term.Write(loc.Row, loc.Col, str)
	}
}

func (g *game) keyboardListener() {
	buf := make([]byte, 1)
	for {
		_, err := os.Stdin.Read(buf)
		if err != nil && !errors.Is(err, io.EOF) {
			return
		}
		g.emitSync(event.KeyPress{Key: buf[0]})
	}
}

func (g *game) wordSpawner() {
	g.emitSync(event.WordSpawn{Word: words.Random()})

	// todo: the naming... and should this even be here?
	slowTickerD := time.Second * 2
	fastSlow := time.Millisecond * 500
	fastTickerD := time.Millisecond * 100
	fastFast := time.Millisecond * 30
	slow := time.NewTicker(slowTickerD)
	fast := time.NewTicker(fastTickerD)

	x := 0
	for {
		increment := int(time.Since(g.startedAt) / (10 * time.Second))
		if increment > x {
			x++
			slowTickerD = max(slowTickerD-time.Duration(x)*50*time.Millisecond, fastSlow)
			fastTickerD = max(fastTickerD-time.Duration(x)*time.Millisecond, fastFast)
			slow.Reset(slowTickerD)
			fast.Reset(fastTickerD)
		}
		select {
		case <-slow.C:
			g.emitSync(event.WordSpawn{Word: words.Random()})
			fast.Reset(fastTickerD)
		case <-fast.C:
			if len(g.words) == 0 {
				g.emitSync(event.WordSpawn{Word: words.Random()})
				slow.Reset(slowTickerD)
			}
		}
	}
}

func (g *game) pulse() {
	for range time.Tick(time.Second * 1) {
		g.emitSync(event.Pulse{})
	}
}
