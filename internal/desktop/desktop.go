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

// Icon draws the application mark as a PNG: a play triangle inside an open ring
// of time, in white on a rounded square of the given color. The geometry matches
// internal/web/static/icon.svg.
func Icon(size int, fill color.RGBA) ([]byte, error) {
	const samples = 4 // per pixel and axis, for smooth edges
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			inside, white := 0, 0
			for i := range samples * samples {
				u := (float64(x) + (float64(i%samples)+0.5)/samples) / float64(size) * 100
				v := (float64(y) + (float64(i/samples)+0.5)/samples) / float64(size) * 100
				if !inPlate(u, v) {
					continue
				}
				inside++
				if inMark(u, v) {
					white++
				}
			}
			if inside == 0 {
				continue
			}
			mix := func(c uint8) uint8 { return uint8((int(c)*(inside-white) + 255*white) / inside) }
			img.SetNRGBA(x, y, color.NRGBA{
				R: mix(fill.R), G: mix(fill.G), B: mix(fill.B),
				A: uint8(inside * 255 / (samples * samples)),
			})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// inPlate reports whether a point of a 100 by 100 canvas is on the background.
func inPlate(u, v float64) bool {
	const half, corner = 48.0, 22.0
	dx := max(math.Abs(u-50)-(half-corner), 0)
	dy := max(math.Abs(v-50)-(half-corner), 0)
	return math.Hypot(dx, dy) <= corner
}

// inMark reports whether a point belongs to the ring or the triangle.
func inMark(u, v float64) bool {
	const radius, stroke = 31.0, 9.0
	dx, dy := u-50, v-50
	// the ring is open in the upper left quarter, with round ends
	if !(dx < 0 && dy < 0) && math.Abs(math.Hypot(dx, dy)-radius) <= stroke/2 {
		return true
	}
	if math.Hypot(dx, dy+radius) <= stroke/2 || math.Hypot(dx+radius, dy) <= stroke/2 {
		return true
	}
	return u >= 42 && math.Abs(v-50) <= (66-u)*14/24
}
