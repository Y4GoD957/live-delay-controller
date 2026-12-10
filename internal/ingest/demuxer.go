package ingest

import (
	"errors"
	"fmt"
	"time"

	"github.com/bluenviron/gortmplib/pkg/message"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

var errEnhanced = errors.New("enhanced RTMP codecs are not supported: configure OBS for H.264 video and AAC audio")

// demuxer tracks codec configuration for one publishing session.
type demuxer struct {
	session uint64
	config  media.Config
	current *media.Config // snapshot shared by packets until config changes
}

func (d *demuxer) snapshot() *media.Config {
	if d.current == nil {
		c := d.config
		d.current = &c
	}
	return d.current
}

// demux returns the packet carried by msg, or nil if msg carries no media.
func (d *demuxer) demux(msg message.Message, now time.Time) (*media.Packet, error) {
	switch m := msg.(type) {
	case *message.Video:
		return d.video(m, now)

	case *message.Audio:
		return d.audio(m, now)

	case *message.DataAMF0:
		d.config.Metadata = m
		d.current = nil
		return nil, nil

	case *message.VideoExSequenceStart, *message.VideoExCodedFrames, *message.VideoExFramesX,
		*message.VideoExMultitrack, *message.AudioExSequenceStart, *message.AudioExCodedFrames,
		*message.AudioExMultitrack:
		return nil, errEnhanced

	default:
		return nil, nil // protocol control and commands
	}
}

func (d *demuxer) video(m *message.Video, now time.Time) (*media.Packet, error) {
	if m.FrameType == message.VideoFrameTypeCommand {
		return nil, nil
	}
	if m.Codec != message.CodecH264 {
		return nil, fmt.Errorf("unsupported video codec %d: only H.264 is supported", m.Codec)
	}

	switch m.PacketType {
	case message.VideoPacketTypeConfig:
		if m.AVCConfig != nil {
			d.config.Video = m
			d.current = nil
		}

	case message.VideoPacketTypeAU:
		if d.config.Video == nil {
			return nil, nil // undecodable without SPS/PPS
		}
		lengthSize := int(d.config.Video.AVCConfig.LengthSizeMinusOne) + 1
		return &media.Packet{
			Kind:      media.KindVideo,
			Session:   d.session,
			DTS:       m.DTS,
			PTSOffset: m.PTSDelta,
			Keyframe:  m.FrameType == message.VideoFrameTypeKeyFrame && media.ContainsIDR(m.AU, lengthSize),
			Data:      m.AU,
			Arrival:   now,
			Config:    d.snapshot(),
		}, nil
	}

	return nil, nil
}

func (d *demuxer) audio(m *message.Audio, now time.Time) (*media.Packet, error) {
	if m.Codec == 0 {
		return nil, nil // empty message
	}
	if m.Codec != message.CodecMPEG4Audio {
		return nil, fmt.Errorf("unsupported audio codec %d: only AAC is supported", m.Codec)
	}

	if m.AACType == message.AudioAACTypeConfig {
		if m.AACConfig != nil {
			d.config.Audio = m
			d.current = nil
		}
		return nil, nil
	}

	if d.config.Audio == nil {
		return nil, nil
	}
	return &media.Packet{
		Kind:    media.KindAudio,
		Session: d.session,
		DTS:     m.DTS,
		Data:    m.AU,
		Arrival: now,
		Config:  d.snapshot(),
	}, nil
}
