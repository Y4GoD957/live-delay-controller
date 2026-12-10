package slate

import (
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // decoders of the accepted background formats
	_ "image/png"
	"io"
	"os"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	_ "golang.org/x/image/webp"
)

const (
	maxImageBytes = 8 << 20
	maxImageSide  = 4096
	maxAudioBytes = 4 << 20
	// MaxBackgroundBps bounds what a background image may cost at 1080p. The
	// screen is encoded without loss, so detailed pictures are expensive.
	MaxBackgroundBps = 6e6
)

// ErrTooDetailed means a background image would need too high a bit rate.
var ErrTooDetailed = errors.New("the background image has too much detail: use a graphic with large flat areas")

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file is larger than %d MB", limit>>20)
	}
	return data, nil
}

// LoadImage reads a PNG, JPEG or WebP picture.
func LoadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	if info.Size() > maxImageBytes {
		return nil, fmt.Errorf("image is larger than %d MB", maxImageBytes>>20)
	}
	// dimensions first, so a small file cannot claim a huge picture
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, fmt.Errorf("image must be PNG, JPEG or WebP: %w", err)
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxImageSide || cfg.Height > maxImageSide {
		return nil, fmt.Errorf("image is larger than %d pixels", maxImageSide)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return img, nil
}

// Audio is a sound loop already encoded as AAC. It is sent as it is, so it must
// have the sample rate and channel count of the stream.
type Audio struct {
	SampleRate int
	Channels   int
	Frames     [][]byte
}

// LoadAudio reads an AAC-LC file in ADTS format (usually ".aac").
func LoadAudio(path string) (*Audio, error) {
	data, err := readLimited(path, maxAudioBytes)
	if err != nil {
		return nil, fmt.Errorf("open audio: %w", err)
	}
	var packets mpeg4audio.ADTSPackets
	if err := packets.Unmarshal(data); err != nil {
		return nil, fmt.Errorf("audio must be an AAC file in ADTS format: %w", err)
	}
	if len(packets) == 0 {
		return nil, errors.New("the audio file is empty")
	}
	first := packets[0]
	a := &Audio{SampleRate: first.SampleRate, Channels: int(first.ChannelConfig)}
	if first.Type != mpeg4audio.ObjectTypeAACLC || a.Channels < 1 || a.Channels > 2 {
		return nil, errors.New("the audio file must be AAC-LC, mono or stereo")
	}
	for _, p := range packets {
		if p.SampleRate != a.SampleRate || int(p.ChannelConfig) != a.Channels || p.Type != first.Type {
			return nil, errors.New("the audio file changes format midway")
		}
		a.Frames = append(a.Frames, p.AU)
	}
	return a, nil
}
