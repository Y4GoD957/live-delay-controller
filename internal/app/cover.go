package app

import (
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
	"github.com/Y4GoD957/live-delay-controller/internal/slate"
)

// SlateCover builds transition screens with the given appearance.
func SlateCover(style slate.Style) delay.CoverFactory {
	return func(source *media.Config, frame time.Duration) (delay.Cover, error) {
		s, err := slate.New(style, source, frame)
		if err != nil {
			return nil, err
		}
		return s, nil
	}
}
