package event

type Event interface {
	i()
}

type KeyPress struct {
	Key byte
}

func (KeyPress) i() {}

type WordSpawn struct {
	Word string
}

func (WordSpawn) i() {}

type WordDespawn struct {
	Row, Col int
}

func (WordDespawn) i() {}

type Pulse struct{}

func (Pulse) i() {}

type GameOver struct{}

func (GameOver) i() {}

type GameStop struct{}

func (GameStop) i() {}
