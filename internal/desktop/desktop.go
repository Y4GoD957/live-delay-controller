// Package desktop holds the operating system integration of the application:
// tray icon, window, single instance, start with the system and dialogs.
package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// MenuItem is one entry of the tray menu.
type MenuItem struct {
	Label    string // empty draws a separator
	Checked  bool
	Disabled bool
	Default  bool // shown in bold; also run by double click
	Action   func()
	Submenu  []MenuItem
}

// Icon draws the application icon, a ring with a clock hand, in the given color.
func Icon(size int, fill color.RGBA) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	center := float64(size-1) / 2
	radius := float64(size) * 0.48
	hand := float64(size) * 0.07
	for y := range size {
		for x := range size {
			dx, dy := float64(x)-center, float64(y)-center
			d := math.Hypot(dx, dy)
			// one pixel of smoothing at the edge
			alpha := min(max(radius-d+0.5, 0), 1)
			if alpha == 0 {
				continue
			}
			c := color.NRGBA{R: fill.R, G: fill.G, B: fill.B, A: uint8(alpha * 255)}
			vertical := math.Abs(dx) <= hand && dy <= hand && dy >= -radius*0.65
			horizontal := math.Abs(dy) <= hand && dx >= -hand && dx <= radius*0.45
			if vertical || horizontal {
				c.R, c.G, c.B = 255, 255, 255
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
