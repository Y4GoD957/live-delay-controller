package slate

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strconv"
	"strings"
	"time"

	scaler "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	// maxLogoBytes bounds the logo file, which is read into memory.
	maxLogoBytes = 4 << 20
	// the logo is scaled to at most this fraction of the picture, because
	// detailed areas are sent uncompressed
	maxLogoFraction = 4
)

// ParseColor reads a "#rrggbb" color.
func ParseColor(s string) (color.RGBA, error) {
	if len(s) == 7 && s[0] == '#' {
		if v, err := strconv.ParseUint(s[1:], 16, 32); err == nil {
			return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, nil
		}
	}
	return color.RGBA{}, fmt.Errorf("invalid color %q: use #rrggbb", s)
}

// LoadLogo reads a PNG logo.
func LoadLogo(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open logo: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("open logo: %w", err)
	}
	if info.Size() > maxLogoBytes {
		return nil, fmt.Errorf("logo is larger than %d MB", maxLogoBytes>>20)
	}
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return nil, fmt.Errorf("logo must be a PNG file: %w", err)
	}
	if cfg.Width > 4096 || cfg.Height > 4096 {
		return nil, fmt.Errorf("logo is larger than 4096 pixels")
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, fmt.Errorf("open logo: %w", err)
	}
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode logo: %w", err)
	}
	return img, nil
}

// Render draws the slate. countdown is hidden when zero or negative.
func Render(width, height int, style Style, countdown time.Duration) (*image.RGBA, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), image.NewUniform(style.Background), image.Point{}, draw.Src)
	if style.Image != nil {
		fill(img, style.Image)
	}

	parsed, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return nil, fmt.Errorf("load font: %w", err)
	}
	face := func(size float64) (font.Face, error) {
		return opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	}

	scale := style.TextScale
	if scale <= 0 {
		scale = 1
	}
	// sizes follow the shorter side, so that a vertical picture does not get
	// text too large for its width
	short := min(width, height)
	main, err := face(float64(short) / 18 * scale)
	if err != nil {
		return nil, fmt.Errorf("load font: %w", err)
	}
	defer main.Close()

	lines := wrap(main, style.Text, width*8/10)
	lineHeight := int(float64(short) / 13 * scale)
	top := height/2 - len(lines)*lineHeight/2

	if style.Logo != nil {
		logo := scaleDown(style.Logo, width/maxLogoFraction, height/maxLogoFraction)
		b := logo.Bounds()
		at := image.Pt(position(style.Align, width, b.Dx()), max(top-b.Dy()-lineHeight/2, 0))
		draw.Draw(img, b.Sub(b.Min).Add(at), logo, b.Min, draw.Over)
	}

	ink := style.TextColor
	if ink.A == 0 {
		ink = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
	text := func(f font.Face, s string, baseline int) {
		d := font.Drawer{Dst: img, Src: image.NewUniform(ink), Face: f}
		d.Dot = fixed.P(position(style.Align, width, d.MeasureString(s).Ceil()), baseline)
		d.DrawString(s)
	}
	for i, line := range lines {
		text(main, line, top+(i+1)*lineHeight-lineHeight/4)
	}

	if countdown > 0 {
		big, err := face(float64(short) / 10 * scale)
		if err != nil {
			return nil, fmt.Errorf("load font: %w", err)
		}
		defer big.Close()
		s := int((countdown + time.Second - 1) / time.Second)
		text(big, fmt.Sprintf("%d:%02d", s/60, s%60), top+len(lines)*lineHeight+short/8)
	}

	return img, nil
}

// position is the left edge of content of the given width.
func position(align string, width, content int) int {
	switch align {
	case "left":
		return width / 10
	case "right":
		return width - width/10 - content
	}
	return (width - content) / 2
}

// fill covers dst with src, keeping the aspect ratio and cropping the excess.
func fill(dst *image.RGBA, src image.Image) {
	b, d := src.Bounds(), dst.Bounds()
	crop := b
	if b.Dx()*d.Dy() > d.Dx()*b.Dy() { // wider than the picture
		w := b.Dy() * d.Dx() / d.Dy()
		crop.Min.X += (b.Dx() - w) / 2
		crop.Max.X = crop.Min.X + w
	} else {
		h := b.Dx() * d.Dy() / d.Dx()
		crop.Min.Y += (b.Dy() - h) / 2
		crop.Max.Y = crop.Min.Y + h
	}
	scaler.ApproxBiLinear.Scale(dst, d, src, crop, scaler.Over, nil)
}

// wrap splits text into lines no wider than limit pixels.
func wrap(f font.Face, text string, limit int) []string {
	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		line := ""
		for _, word := range strings.Fields(paragraph) {
			candidate := strings.TrimSpace(line + " " + word)
			if line != "" && font.MeasureString(f, candidate).Ceil() > limit {
				lines = append(lines, line)
				candidate = word
			}
			line = candidate
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// scaleDown shrinks an image to fit, by nearest neighbour.
func scaleDown(src image.Image, maxW, maxH int) image.Image {
	b := src.Bounds()
	if b.Dx() <= maxW && b.Dy() <= maxH {
		return src
	}
	w, h := maxW, b.Dy()*maxW/b.Dx()
	if h > maxH {
		w, h = b.Dx()*maxH/b.Dy(), maxH
	}
	w, h = max(w, 1), max(h, 1)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dst.Set(x, y, src.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
		}
	}
	return dst
}

// toPicture converts to limited-range BT.709 4:2:0, padding to whole
// macroblocks by repeating the edge.
func toPicture(img *image.RGBA) *picture {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	p := newPicture(width, height)
	stride := p.mbw * 16

	rgb := func(x, y int) (int, int, int) {
		i := img.PixOffset(min(x, width-1), min(y, height-1))
		return int(img.Pix[i]), int(img.Pix[i+1]), int(img.Pix[i+2])
	}
	for y := range p.mbh * 16 {
		for x := range stride {
			r, g, b := rgb(x, y)
			p.y[y*stride+x] = byte(16 + (11966*r+40254*g+4064*b+32768)>>16)
		}
	}
	for y := range p.mbh * 8 {
		for x := range p.mbw * 8 {
			var r, g, b int
			for _, o := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				pr, pg, pb := rgb(2*x+o[0], 2*y+o[1])
				r, g, b = r+pr, g+pg, b+pb
			}
			r, g, b = r/4, g/4, b/4
			p.cb[y*p.mbw*8+x] = byte(128 + (-6596*r-22189*g+28784*b+32768)>>16)
			p.cr[y*p.mbw*8+x] = byte(128 + (28784*r-26145*g-2639*b+32768)>>16)
		}
	}
	return p
}
