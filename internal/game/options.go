package game

import "time"

type Option func(*config)

func WithMaxPenalty(maxPenalty int) Option {
	return func(opts *config) {
		opts.maxPenalty = maxPenalty
	}
}

func WithWordSpawnCadence(d time.Duration) Option {
	return func(opts *config) {
		opts.wordSpawnCadence = d
	}
}

func WithSpeedup(d time.Duration) Option {
	return func(opts *config) {
		opts.speedup = d
	}
}

func WithSpeedupInterval(d time.Duration) Option {
	return func(opts *config) {
		opts.speedupInterval = d
	}
}

func apply(game *Game, defaultConfig config, opts ...Option) {
	for _, opt := range opts {
		opt(&defaultConfig)
	}
	game.maxPenalty = defaultConfig.maxPenalty
	game.wordSpawnCadence = defaultConfig.wordSpawnCadence
	game.speedup = defaultConfig.speedup
	game.speedupInterval = defaultConfig.speedupInterval
}
