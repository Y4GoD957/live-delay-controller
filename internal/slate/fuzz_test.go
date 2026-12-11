package slate

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/abema/go-mp4"
	"github.com/bluenviron/gortmplib/pkg/message"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// The screen is built from the parameters of the incoming stream. Whatever they
// are, building it either works or says why: it never panics.
func FuzzSourceParameters(f *testing.F) {
	f.Add(spsNAL(1280, 720, profileHigh, 0, 31), 30)
	f.Add(spsNAL(1920, 1080, profileMain, 0, 40), 60)
	f.Add([]byte{0x67, 0x64, 0x00}, 0)
	f.Fuzz(func(t *testing.T, sps []byte, fps int) {
		if len(sps) > 512 || fps < 0 || fps > 1000 {
			return
		}
		frame := time.Duration(0)
		if fps > 0 {
			frame = time.Second / time.Duration(fps)
		}
		source := &media.Config{Video: &message.Video{AVCConfig: &mp4.AVCDecoderConfiguration{
			SequenceParameterSets: []mp4.AVCParameterSet{{Length: uint16(len(sps)), NALUnit: sps}},
		}}}
		s, err := New(DefaultStyle(), source, frame)
		if err == nil && (s.Video(time.Minute) == nil || s.FrameInterval() <= 0) {
			t.Error("a screen that cannot produce video")
		}
	})
}

// Files chosen for the screen are read from disk and may be anything.
func FuzzAssets(f *testing.F) {
	silence, err := silentAAC(2)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(append([]byte{0xff, 0xf1, 0x4c, 0x80, 0x01, 0x1f, 0xfc}, silence...))
	f.Add([]byte("\x89PNG\r\n\x1a\n"))
	f.Add([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "))
	f.Fuzz(func(t *testing.T, data []byte) {
		path := filepath.Join(t.TempDir(), "asset")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, _ = LoadAudio(path)
		_, _ = LoadImage(path)
		_, _ = LoadLogo(path)
	})
}
