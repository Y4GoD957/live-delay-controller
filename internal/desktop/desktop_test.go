package desktop

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

func TestIconIsAValidPNG(t *testing.T) {
	data, err := Icon(32, color.RGBA{R: 10, G: 200, B: 10, A: 255})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 32 {
		t.Errorf("size = %v", img.Bounds())
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Error("corner is not transparent")
	}
}
