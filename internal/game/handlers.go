package game

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"
	"unicode"

	"github.com/doza-daniel/typer/internal/event"
	"github.com/doza-daniel/typer/internal/words"
)

func (g *Game) eventHandler(ev event.Event, emit emitter) error {
	switch ev := ev.(type) {
	case event.KeyPress:
		return g.keyPressHandler(ev, emit)
	case event.WordSpawn:
		return g.wordSpawnHandler(ev, emit)
	case event.WordDespawn:
		return g.wordDespawnHandler(ev, emit)
	case event.GameOver:
		return g.GameOverHandler(ev, emit)
	case event.GameStop:
		return g.stopHandler(ev)
	case event.Pulse:
		return g.pulseHandler(ev)
	default:
		return fmt.Errorf("dunno what this is") // panic?
	}
}

func (g *Game) pulseHandler(event.Pulse) error {
	if time.Since(g.lastSpeedup) < g.speedupInterval {
		return nil
	}

	g.lastSpeedup = time.Now()
	g.wordSpawnCadence -= g.speedup
	g.wordSpawnTicker.Reset(g.wordSpawnCadence)

	return nil
}

func (g *Game) stopHandler(event.GameStop) error {
	return errStop
}

func (g *Game) GameOverHandler(_ event.GameOver, emit emitter) error {
	emit(event.GameStop{}, time.Second*5)
	return nil
}

func (g *Game) keyPressHandler(ev event.KeyPress, emit emitter) error {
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
				emit(event.WordDespawn{Row: (*g.inWord).row, Col: (*g.inWord).col}, 0)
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

func (g *Game) wordSpawnHandler(ev event.WordSpawn, emit emitter) error {
	l := loc{
		row: 2 + rand.IntN(g.term.Rows),                      // leave first row for stats
		col: max(1+rand.IntN(g.term.Cols)-len(ev.Word)-4, 0), // todo: remove magic
	}

	w := word{
		str:  ev.Word,
		born: time.Now(),
		ttl:  time.Second * 5,
	}

	g.words[l] = &w

	emit(event.WordDespawn{Row: l.row, Col: l.col}, w.ttl)

	return nil
}

func (g *Game) wordDespawnHandler(ev event.WordDespawn, emit emitter) error {
	l := loc{row: ev.Row, col: ev.Col}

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
