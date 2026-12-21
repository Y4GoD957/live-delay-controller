// Package slate generates the privacy-safe transition screen as compressed
// media compatible with the incoming stream: same resolution and frame rate,
// and silent AAC in the same audio configuration. Nothing is transcoded.
package slate

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/abema/go-mp4"
	"github.com/bluenviron/gortmplib/pkg/message"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

const (
	keyframeEvery   = 2 * time.Second
	samplesPerFrame = 1024 // AAC
	// the largest picture, in either orientation: 2560x1440 or 1440x2560
	maxSide = 2560
	maxArea = 2560 * 1440
)

// Style is what the slate looks like.
type Style struct {
	Background color.RGBA
	Text       string
	Countdown  bool
	Logo       image.Image // optional
	Image      image.Image // optional background, cropped to fill the picture
	TextColor  color.RGBA  // zero means white
	TextScale  float64     // 1 is the normal size; zero means 1
	Align      string      // "left", "right" or centered
	Audio      *Audio      // optional loop; silence without it
}

// DefaultStyle is the slate used when nothing is configured.
func DefaultStyle() Style {
	return Style{
		Background: color.RGBA{R: 0x14, G: 0x16, B: 0x1c, A: 255},
		Text:       "Proteção contra Stream Sniping ativada. A transmissão retornará em instantes.",
		Countdown:  true,
	}
}

// Slate produces the packets of one transition screen. It is not safe for
// concurrent use.
type Slate struct {
	style         Style
	width, height int
	config        *media.Config

	frame   time.Duration
	audio   time.Duration // zero without audio
	silence []byte
	loop    [][]byte // custom sound, nil for silence
	next    int      // next frame of the loop
	gop     int
	warning string

	shown     int // countdown seconds currently drawn
	current   *picture
	keyframe  []byte // cached IDR of current
	idrID     uint32
	sinceIDR  int
	generated int // video frames produced
}

// New builds a slate matching the stream described by source, whose video frames
// are frame apart.
func New(style Style, source *media.Config, frame time.Duration) (*Slate, error) {
	if source == nil || source.Video == nil || source.Video.AVCConfig == nil {
		return nil, errors.New("slate: the video configuration of the source is unknown")
	}
	avcc := source.Video.AVCConfig
	if len(avcc.SequenceParameterSets) == 0 {
		return nil, errors.New("slate: the source has no sequence parameter set")
	}
	var sps h264.SPS
	if err := sps.Unmarshal(avcc.SequenceParameterSets[0].NALUnit); err != nil {
		return nil, fmt.Errorf("slate: read source SPS: %w", err)
	}
	width, height := sps.Width(), sps.Height()
	if width < 128 || height < 96 || max(width, height) > maxSide || width*height > maxArea || width%2 != 0 || height%2 != 0 {
		return nil, fmt.Errorf("slate: unsupported source resolution %dx%d", width, height)
	}
	frame = frameInterval(sps.FPS(), frame)

	s := &Slate{
		style:  style,
		width:  width,
		height: height,
		frame:  frame,
		gop:    max(int(keyframeEvery/frame), 1),
		shown:  -1,
	}

	// keep the source profile and level so decoders are not reconfigured more
	// than necessary
	profile, compatibility, level := sps.ProfileIdc, uint8(0), sps.LevelIdc
	switch profile {
	case profileBaseline:
		compatibility = 0xc0
	case profileMain:
	default:
		profile = profileHigh
	}
	spsData := spsNAL(width, height, profile, compatibility, level)
	ppsData := ppsNAL()

	video := &message.Video{
		FrameType:  message.VideoFrameTypeKeyFrame,
		Codec:      message.CodecH264,
		PacketType: message.VideoPacketTypeConfig,
		AVCConfig: &mp4.AVCDecoderConfiguration{
			AnyTypeBox:                 mp4.AnyTypeBox{Type: mp4.BoxTypeAvcC()},
			ConfigurationVersion:       1,
			Profile:                    profile,
			ProfileCompatibility:       compatibility,
			Level:                      level,
			LengthSizeMinusOne:         3,
			NumOfSequenceParameterSets: 1,
			SequenceParameterSets:      []mp4.AVCParameterSet{{Length: uint16(len(spsData)), NALUnit: spsData}},
			NumOfPictureParameterSets:  1,
			PictureParameterSets:       []mp4.AVCParameterSet{{Length: uint16(len(ppsData)), NALUnit: ppsData}},
		},
	}
	s.config = &media.Config{Video: video, Audio: source.Audio}

	if a := source.Audio; a != nil && a.AACConfig != nil {
		rate := a.AACConfig.SampleRate
		silence, err := silentAAC(int(a.AACConfig.ChannelConfig))
		if err != nil {
			return nil, err
		}
		if rate <= 0 {
			return nil, errors.New("slate: unknown audio sample rate")
		}
		s.silence = silence
		s.audio = time.Duration(samplesPerFrame) * time.Second / time.Duration(rate)
		if loop := style.Audio; loop != nil {
			if loop.SampleRate == rate && loop.Channels == int(a.AACConfig.ChannelConfig) {
				s.loop = loop.Frames
			} else {
				s.warning = fmt.Sprintf("the sound file is %d Hz with %d channels and the stream is %d Hz with %d: using silence",
					loop.SampleRate, loop.Channels, rate, a.AACConfig.ChannelConfig)
			}
		}
	}

	// fail now, not on air
	if err := s.draw(0); err != nil {
		return nil, err
	}
	// an image that is affordable at 1080p may not be at a larger size
	if style.Image != nil && s.keyframeBps() > MaxBackgroundBps*max(1, float64(width*height)/(1920*1080)) {
		s.style.Image = nil
		s.warning = ErrTooDetailed.Error() + ": using the background color"
		if err := s.draw(0); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// keyframeBps is the bit rate spent on keyframes of the current picture.
func (s *Slate) keyframeBps() float64 {
	return float64(len(s.current.idrNAL(0))*8) / keyframeEvery.Seconds()
}

// Warning explains any part of the style that could not be used.
func (s *Slate) Warning() string { return s.warning }

// CheckImage reports whether the style's background image is affordable at
// 1080p.
func CheckImage(style Style) error {
	if style.Image == nil {
		return nil
	}
	img, err := Render(1920, 1080, style, 2*time.Minute)
	if err != nil {
		return err
	}
	p := toPicture(img)
	p.flatten()
	if bps := float64(len(p.idrNAL(0))*8) / keyframeEvery.Seconds(); bps > MaxBackgroundBps {
		return fmt.Errorf("%w (about %.1f Mbps, limit %.0f)", ErrTooDetailed, bps/1e6, MaxBackgroundBps/1e6)
	}
	return nil
}

// frameInterval prefers the rate declared by the source, which is exact, as long
// as it agrees with what was measured; some encoders declare field rates.
func frameInterval(declared float64, measured time.Duration) time.Duration {
	if declared >= 10 && declared <= 240 {
		interval := time.Duration(float64(time.Second) / declared)
		if measured <= 0 || (interval-measured).Abs() < measured/20 {
			return interval
		}
	}
	return standardInterval(measured)
}

// standardInterval snaps a measured frame interval to the common frame rate it
// came from. A slate that ran slightly fast or slow would make decoders drop or
// duplicate frames.
func standardInterval(measured time.Duration) time.Duration {
	if measured <= 0 || measured > 100*time.Millisecond {
		return time.Second / 30
	}
	best, distance := measured, measured/40 // 2.5 %
	for _, fps := range []float64{24000.0 / 1001, 24, 25, 30000.0 / 1001, 30, 48, 50, 60000.0 / 1001, 60, 120} {
		interval := time.Duration(float64(time.Second) / fps)
		if d := (interval - measured).Abs(); d < distance {
			best, distance = interval, d
		}
	}
	return best
}

// silentAAC returns an AAC-LC frame without any spectral data.
func silentAAC(channels int) ([]byte, error) {
	var w bitWriter
	stream := func() {
		w.u(8, 0) // global_gain
		w.u(1, 0) // reserved
		w.u(2, 0) // only long window
		w.u(1, 0) // window shape
		w.u(6, 0) // max_sfb: no bands
		w.u(1, 0) // no prediction
		w.u(3, 0) // no pulse, TNS or gain control
	}
	switch channels {
	case 1:
		w.u(3, 0) // single channel element
		w.u(4, 0)
		stream()
	case 2:
		w.u(3, 1) // channel pair element
		w.u(4, 0)
		w.u(1, 0) // separate windows
		stream()
		stream()
	default:
		return nil, fmt.Errorf("slate: %d audio channels are not supported, use mono or stereo", channels)
	}
	w.u(3, 7) // end
	w.align()
	return w.data, nil
}

// FrameInterval is the spacing of video packets.
func (s *Slate) FrameInterval() time.Duration { return s.frame }

// AudioInterval is the spacing of audio packets, zero without audio.
func (s *Slate) AudioInterval() time.Duration { return s.audio }

func (s *Slate) draw(seconds int) error {
	img, err := Render(s.width, s.height, s.style, time.Duration(seconds)*time.Second)
	if err != nil {
		return fmt.Errorf("slate: %w", err)
	}
	s.shown = seconds
	s.current = toPicture(img)
	if s.style.Image != nil {
		s.current.flatten()
	}
	s.keyframe = nil
	return nil
}

// lengthPrefixed converts a NAL unit to the AVCC layout used by RTMP.
func lengthPrefixed(unit []byte) []byte {
	out := make([]byte, 4+len(unit))
	binary.BigEndian.PutUint32(out, uint32(len(unit)))
	copy(out[4:], unit)
	return out
}

// Restart makes the next video packet a keyframe.
func (s *Slate) Restart() { s.generated, s.next = 0, 0 }

// Video returns the next video packet. remaining updates the countdown. The
// caller sets timestamps, session and arrival.
func (s *Slate) Video(remaining time.Duration) *media.Packet {
	seconds := 0
	if s.style.Countdown && remaining > 0 {
		seconds = int((remaining + time.Second - 1) / time.Second)
	}

	previous := s.current
	if seconds != s.shown {
		// rendering cannot fail here: New already rendered with this style
		_ = s.draw(seconds)
	}

	p := &media.Packet{Kind: media.KindVideo, Config: s.config}
	if s.generated%s.gop == 0 {
		if s.keyframe == nil {
			s.keyframe = lengthPrefixed(s.current.idrNAL(0))
		}
		p.Data = s.keyframe
		// consecutive IDR pictures must carry different identifiers
		if s.idrID%2 == 1 {
			p.Data = lengthPrefixed(s.current.idrNAL(1))
		}
		s.idrID++
		s.sinceIDR = 0
		p.Keyframe = true
	} else {
		s.sinceIDR++
		var update []int
		if previous != s.current {
			update = s.current.changed(previous)
		}
		p.Data = lengthPrefixed(s.current.pNAL(uint32(s.sinceIDR), update))
	}
	s.generated++
	return p
}

// Audio returns the next audio packet: the configured loop, or silence. It never
// uses anything from the incoming stream.
func (s *Slate) Audio() *media.Packet {
	data := s.silence
	if len(s.loop) > 0 {
		data = s.loop[s.next%len(s.loop)]
		s.next++
	}
	return &media.Packet{Kind: media.KindAudio, Config: s.config, Data: data}
}
