package app

import (
	"log/slog"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
	"github.com/Y4GoD957/live-delay-controller/internal/slate"
)

// SlateCover builds transition screens with the given appearance, logging any
// part of it that cannot be used with the incoming stream.
func SlateCover(style slate.Style, log *slog.Logger) delay.CoverFactory {
	return func(source *media.Config, frame time.Duration) (delay.Cover, error) {
		s, err := slate.New(style, source, frame)
		if err != nil {
			return nil, err
		}
		if w := s.Warning(); w != "" && log != nil {
			// not on the playout goroutine: handlers may call back into it
			go log.Warn("transition screen", "problem", w)
		}
		return s, nil
	}
}
