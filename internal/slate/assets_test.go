package slate

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
)

func write(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// bands is a graphic background: large flat areas in a few colors.
func bands() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 640, 360))
	for y := range 360 {
		for x := range 640 {
			img.Set(x, y, color.RGBA{R: uint8(40 + 60*(y/120)), G: 30, B: 90, A: 255})
		}
	}
	return img
}

func noise() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 640, 360))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range img.Pix {
		img.Pix[i] = uint8(r.Uint32())
	}
	return img
}

func TestLoadsPNGJPEGAndWebP(t *testing.T) {
	var asPNG, asJPEG bytes.Buffer
	if err := png.Encode(&asPNG, bands()); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&asJPEG, bands(), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	// a 1x1 WebP picture
	webp, err := base64.StdEncoding.DecodeString("UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA")
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"a.png": asPNG.Bytes(), "a.jpg": asJPEG.Bytes(), "a.webp": webp} {
		if _, err := LoadImage(write(t, name, data)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, data := range map[string][]byte{
		"text.png":      []byte("not a picture"),
		"truncated.png": asPNG.Bytes()[:60],
		"huge.png":      append(asPNG.Bytes(), make([]byte, maxImageBytes)...),
	} {
		if _, err := LoadImage(write(t, name, data)); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestGraphicImagesAreAffordableAndNoisyOnesAreNot(t *testing.T) {
	style := DefaultStyle()
	style.Image = bands()
	if err := CheckImage(style); err != nil {
		t.Errorf("graphic background: %v", err)
	}
	var asJPEG bytes.Buffer
	if err := jpeg.Encode(&asJPEG, bands(), &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	var err error
	if style.Image, err = LoadImage(write(t, "bands.jpg", asJPEG.Bytes())); err != nil {
		t.Fatal(err)
	}
	if err := CheckImage(style); err != nil {
		t.Errorf("compressed graphic background: %v", err)
	}
	style.Image = noise()
	if err := CheckImage(style); !errors.Is(err, ErrTooDetailed) {
		t.Errorf("noise accepted: %v", err)
	}

	// on air, an unaffordable image gives way to the color instead of failing
	s, err := New(style, source(1920, 1080, profileHigh, 2), time.Second/30)
	if err != nil {
		t.Fatal(err)
	}
	if s.Warning() == "" || s.keyframeBps() > MaxBackgroundBps {
		t.Errorf("no fallback: %q, %.0f bit/s", s.Warning(), s.keyframeBps())
	}
}

func TestFlattenKeepsTheErrorBounded(t *testing.T) {
	original := toPicture(noise())
	flat := toPicture(noise())
	// nearly flat noise, as a JPEG would leave
	for i := range original.y {
		original.y[i] = 100 + original.y[i]%5
		flat.y[i] = original.y[i]
	}
	for i := range original.cb {
		original.cb[i], original.cr[i] = 128+original.cb[i]%3, 128+original.cr[i]%3
		flat.cb[i], flat.cr[i] = original.cb[i], original.cr[i]
	}
	flat.flatten()
	changed := 0
	for i := range original.y {
		d := int(original.y[i]) - int(flat.y[i])
		if d < -lumaTolerance || d > lumaTolerance {
			t.Fatalf("sample %d moved by %d", i, d)
		}
		if d != 0 {
			changed++
		}
	}
	if changed == 0 || len(flat.idrNAL(0)) > len(original.idrNAL(0))/10 {
		t.Errorf("not flattened: %d then %d bytes", len(original.idrNAL(0)), len(flat.idrNAL(0)))
	}
}

func adts(t *testing.T, rate int, channels uint8, frames ...[]byte) []byte {
	t.Helper()
	var packets mpeg4audio.ADTSPackets
	for _, f := range frames {
		packets = append(packets, &mpeg4audio.ADTSPacket{
			Type: mpeg4audio.ObjectTypeAACLC, SampleRate: rate, ChannelConfig: channels, AU: f,
		})
	}
	data, err := packets.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCustomSoundLoopsAndNeverMismatches(t *testing.T) {
	a, b := []byte{1, 2, 3}, []byte{4, 5, 6, 7}
	loop, err := LoadAudio(write(t, "loop.aac", adts(t, 48000, 2, a, b)))
	if err != nil {
		t.Fatal(err)
	}
	style := DefaultStyle()
	style.Audio = loop
	s, err := New(style, source(1280, 720, profileHigh, 2), time.Second/30)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][]byte{a, b, a, b, a} {
		if got := s.Audio().Data; !bytes.Equal(got, want) {
			t.Fatalf("packet %d = %v, want %v", i, got, want)
		}
	}
	s.Restart()
	if !bytes.Equal(s.Audio().Data, a) {
		t.Error("a new period does not start the sound over")
	}

	// a stream with another format gets silence, with an explanation
	mono, err := New(style, source(1280, 720, profileHigh, 1), time.Second/30)
	if err != nil {
		t.Fatal(err)
	}
	silence, err := silentAAC(1)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mono.Audio().Data, silence) || !strings.Contains(mono.Warning(), "silence") {
		t.Errorf("mismatched sound used: %q", mono.Warning())
	}

	for name, data := range map[string][]byte{
		"not-audio.aac": []byte("this is not audio at all"),
		"empty.aac":     {},
		"surround.aac":  adts(t, 48000, 6, a),
	} {
		if _, err := LoadAudio(write(t, name, data)); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestTextStyleChangesThePicture(t *testing.T) {
	render := func(change func(*Style)) []byte {
		style := DefaultStyle()
		change(&style)
		img, err := Render(1280, 720, style, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return img.Pix
	}
	plain := render(func(*Style) {})
	for name, change := range map[string]func(*Style){
		"color": func(s *Style) { s.TextColor = color.RGBA{R: 255, A: 255} },
		"size":  func(s *Style) { s.TextScale = 1.5 },
		"left":  func(s *Style) { s.Align = "left" },
		"right": func(s *Style) { s.Align = "right" },
		"image": func(s *Style) { s.Image = bands() },
	} {
		if bytes.Equal(plain, render(change)) {
			t.Errorf("%s had no effect", name)
		}
	}
}

// the screen with an image background still decodes to exactly what was encoded
func TestImageBackgroundDecodes(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	style := DefaultStyle()
	style.Image = bands()
	s, err := New(style, source(640, 360, profileHigh, 2), time.Second/10)
	if err != nil {
		t.Fatal(err)
	}
	var stream, want bytes.Buffer
	for i := range 25 {
		annexB(&stream, s.Video(30*time.Second-time.Duration(i)*time.Second/10))
		want.Write(planes(s.current, 640, 360))
	}
	in := write(t, "image.h264", stream.Bytes())
	out := filepath.Join(t.TempDir(), "image.yuv")
	log, err := exec.Command(ffmpeg, "-v", "error", "-xerror", "-i", in,
		"-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "yuv420p", out).CombinedOutput()
	if err != nil || len(log) > 0 {
		t.Fatalf("ffmpeg: %v: %s", err, log)
	}
	got, err := os.ReadFile(out)
	if err != nil || !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("decoded picture differs (%v, %d of %d bytes)", err, len(got), want.Len())
	}
}
