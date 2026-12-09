package game

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/doza-daniel/typer/internal/event"
	"github.com/doza-daniel/typer/internal/terminal"
	"github.com/doza-daniel/typer/internal/words"
)

var errStop = errors.New("stop game")

type loc struct {
	row int
	col int
}

type word struct {
	str     string
	born    time.Time
	ttl     time.Duration
	matched bool
}

type Game struct {
	words      map[loc]*word
	points     int
	penalty    int
	maxPenalty int
	buffer     []byte
	inWord     *loc

	startedAt time.Time

	term *terminal.Terminal

	wordSpawnTicker  *time.Ticker
	wordSpawnCadence time.Duration
	speedup          time.Duration
	speedupInterval  time.Duration
	lastSpeedup      time.Time
}

type config struct {
	maxPenalty       int
	wordSpawnCadence time.Duration
	speedup          time.Duration
	speedupInterval  time.Duration
}

var defaultConfig = config{
	maxPenalty:       5,
	wordSpawnCadence: time.Second * 2,
	speedup:          time.Millisecond * 50,
	speedupInterval:  time.Second * 10,
}

func New(term *terminal.Terminal, opts ...Option) *Game {
	g := new(Game)

	g.term = term
	g.buffer = make([]byte, 0, 100)
	g.words = make(map[loc]*word)
	g.startedAt = time.Now()

	apply(g, defaultConfig, opts...)

	g.wordSpawnTicker = time.NewTicker(g.wordSpawnCadence)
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

func (g *Game) Loop(ctx context.Context) error {
	events := make(chan event.Event)

	go pulse(syncEmitter(events))
	go keyboardListener(syncEmitter(events))
	go wordSpawner(syncEmitter(events), g.wordSpawnTicker.C)

	for {
		select {
		case <-ctx.Done():
			return nil
		case ev := <-events:
			if err := g.eventHandler(ev, asyncEmitter(events)); err != nil {
				if errors.Is(err, errStop) {
					return nil
				}
				return err
			}
			g.render()
		}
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

func (g *Game) render() {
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
		g.term.Write(loc.row, loc.col, fmt.Sprintf("%s (%v)", wordColored, secondsToLive))
	}
}
