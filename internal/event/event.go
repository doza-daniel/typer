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

type Over struct{}

func (Over) i() {}

var C = make(chan Event)
