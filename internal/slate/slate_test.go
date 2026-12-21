package slate

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/abema/go-mp4"
	"github.com/bluenviron/gortmplib/pkg/message"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

func source(width, height int, profile uint8, channels int) *media.Config {
	sps := spsNAL(width, height, profile, 0, 42)
	c := &media.Config{Video: &message.Video{AVCConfig: &mp4.AVCDecoderConfiguration{
		SequenceParameterSets: []mp4.AVCParameterSet{{Length: uint16(len(sps)), NALUnit: sps}},
	}}}
	if channels > 0 {
		c.Audio = &message.Audio{AACConfig: &mpeg4audio.AudioSpecificConfig{
			Type: mpeg4audio.ObjectTypeAACLC, SampleRate: 48000, ChannelConfig: uint8(channels),
		}}
	}
	return c
}

// annexB converts a packet, preceded by the parameter sets on keyframes.
func annexB(w *bytes.Buffer, p *media.Packet) {
	start := []byte{0, 0, 0, 1}
	if p.Keyframe {
		avcc := p.Config.Video.AVCConfig
		w.Write(start)
		w.Write(avcc.SequenceParameterSets[0].NALUnit)
		w.Write(start)
		w.Write(avcc.PictureParameterSets[0].NALUnit)
	}
	w.Write(start)
	w.Write(p.Data[4:])
}

func planes(p *picture, width, height int) []byte {
	var out []byte
	for y := range height {
		out = append(out, p.y[y*p.mbw*16:][:width]...)
	}
	for _, c := range [][]byte{p.cb, p.cr} {
		for y := range height / 2 {
			out = append(out, c[y*p.mbw*8:][:width/2]...)
		}
	}
	return out
}

// TestDecodesExactly feeds the generated stream to FFmpeg and compares every
// decoded picture with what was drawn, including countdown updates.
func TestDecodesExactly(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	for _, tc := range []struct {
		name          string
		width, height int
		profile       uint8
	}{
		{"1080p high", 1920, 1080, profileHigh},
		{"720p main", 1280, 720, profileMain},
		{"odd macroblock size baseline", 854, 480, profileBaseline},
		// vertical canvases are taller than any landscape picture accepted
		{"vertical 1080p", 1080, 1920, profileHigh},
		{"vertical 1440p", 1440, 2560, profileHigh},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := DefaultStyle()
			s, err := New(style, source(tc.width, tc.height, tc.profile, 2), 100*time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}

			var stream bytes.Buffer
			var want [][]byte
			// two groups of pictures, with the countdown changing in between
			for i := range 45 {
				remaining := 65*time.Second - time.Duration(i)*100*time.Millisecond
				p := s.Video(remaining)
				annexB(&stream, p)
				want = append(want, planes(s.current, tc.width, tc.height))
			}

			dir := t.TempDir()
			in, out := filepath.Join(dir, "slate.h264"), filepath.Join(dir, "slate.yuv")
			if err := os.WriteFile(in, stream.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			log, err := exec.Command(ffmpeg, "-v", "error", "-xerror", "-i", in,
				"-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "yuv420p", out).CombinedOutput()
			if err != nil || len(log) > 0 {
				t.Fatalf("ffmpeg: %v: %s", err, log)
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}

			size := tc.width * tc.height * 3 / 2
			if len(got) != size*len(want) {
				t.Fatalf("decoded %d frames, want %d", len(got)/size, len(want))
			}
			for i, frame := range want {
				if !bytes.Equal(got[i*size:(i+1)*size], frame) {
					t.Fatalf("frame %d differs from the drawn picture", i)
				}
			}
			t.Logf("%d bytes for %d frames", stream.Len(), len(want))
		})
	}
}

func TestSilentAudioDecodes(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	for channels := 1; channels <= 2; channels++ {
		raw, err := silentAAC(channels)
		if err != nil {
			t.Fatal(err)
		}
		var stream bytes.Buffer
		for range 100 {
			// ADTS header: AAC-LC, 48 kHz
			n := uint32(len(raw) + 7)
			h := []byte{0xff, 0xf1, 0x4c, byte(channels << 6), 0, 0, 0xfc}
			h[3] |= byte(n >> 11)
			binary.BigEndian.PutUint16(h[4:], uint16((n&0x7ff)<<5|0x1f))
			stream.Write(h)
			stream.Write(raw)
		}
		path := filepath.Join(t.TempDir(), "silence.aac")
		if err := os.WriteFile(path, stream.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		log, err := exec.Command(ffmpeg, "-v", "error", "-xerror", "-i", path, "-f", "null", "-").CombinedOutput()
		if err != nil || len(log) > 0 {
			t.Fatalf("%d channels: %v: %s", channels, err, log)
		}
	}
}

func TestSizeStaysModest(t *testing.T) {
	s, err := New(DefaultStyle(), source(1920, 1080, profileHigh, 2), time.Second/60)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for i := range 120 { // one keyframe interval
		total += len(s.Video(time.Minute - time.Duration(i)*time.Second/60).Data)
	}
	// the slate must not need more bandwidth than the gameplay it replaces
	if bps := total * 8 / 2; bps > 4_000_000 {
		t.Errorf("slate needs %d bit/s", bps)
	} else {
		t.Logf("slate needs %d bit/s", bps)
	}
}

func TestRejectsUnsupportedSources(t *testing.T) {
	if _, err := New(DefaultStyle(), nil, time.Second/60); err == nil {
		t.Error("accepted a source without configuration")
	}
	if _, err := New(DefaultStyle(), source(3840, 2160, profileHigh, 2), time.Second/60); err == nil {
		t.Error("accepted 4K")
	}
	if _, err := New(DefaultStyle(), source(2160, 3840, profileHigh, 2), time.Second/60); err == nil {
		t.Error("accepted vertical 4K")
	}
	if _, err := New(DefaultStyle(), source(1280, 720, profileHigh, 6), time.Second/60); err == nil {
		t.Error("accepted 5.1 audio")
	}
}

func TestEmulationPrevention(t *testing.T) {
	got := nal(0x65, []byte{0, 0, 0, 0, 1, 0, 0, 3})
	want := []byte{0x65, 0, 0, 3, 0, 0, 3, 1, 0, 0, 3, 3}
	if !bytes.Equal(got, want) {
		t.Errorf("got % x, want % x", got, want)
	}
}

func TestDeclaredFrameRateWinsWhenPlausible(t *testing.T) {
	ntsc := 16683333 * time.Nanosecond // 60000/1001 frames per second
	if got := frameInterval(60000.0/1001, time.Second/60); got != ntsc {
		t.Errorf("got %v, want %v", got, ntsc)
	}
	if got := frameInterval(60, time.Second/30); got != time.Second/30 {
		t.Errorf("a rate that disagrees with the stream was used: %v", got)
	}
}

func TestFrameIntervalSnapsToStandardRates(t *testing.T) {
	for measured, want := range map[time.Duration]time.Duration{
		33300 * time.Microsecond: time.Second / 30,
		16667 * time.Microsecond: time.Second / 60,
		40 * time.Millisecond:    time.Second / 25,
		0:                        time.Second / 30,
		70 * time.Millisecond:    70 * time.Millisecond,
	} {
		if got := standardInterval(measured); got != want {
			t.Errorf("%v -> %v, want %v", measured, got, want)
		}
	}
}
