package ingest

import (
	"errors"
	"testing"
	"time"

	"github.com/abema/go-mp4"
	"github.com/bluenviron/gortmplib/pkg/message"
)

var (
	idr   = []byte{0, 0, 0, 2, 0x65, 0x00}
	slice = []byte{0, 0, 0, 2, 0x41, 0x00}
)

func videoConfig() *message.Video {
	return &message.Video{
		Codec:      message.CodecH264,
		FrameType:  message.VideoFrameTypeKeyFrame,
		PacketType: message.VideoPacketTypeConfig,
		AVCConfig:  &mp4.AVCDecoderConfiguration{LengthSizeMinusOne: 3},
	}
}

func video(frameType message.VideoFrameType, au []byte) *message.Video {
	return &message.Video{Codec: message.CodecH264, FrameType: frameType, PacketType: message.VideoPacketTypeAU, AU: au}
}

func TestMediaBeforeConfigurationIsDropped(t *testing.T) {
	d := &demuxer{}
	p, err := d.demux(video(message.VideoFrameTypeKeyFrame, idr), time.Now())
	if p != nil || err != nil {
		t.Errorf("got %v, %v", p, err)
	}
}

func TestKeyframeNeedsFlagAndIDR(t *testing.T) {
	d := &demuxer{session: 7}
	if _, err := d.demux(videoConfig(), time.Now()); err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		frameType message.VideoFrameType
		au        []byte
		want      bool
	}{
		"idr":                 {message.VideoFrameTypeKeyFrame, idr, true},
		"flagged without idr": {message.VideoFrameTypeKeyFrame, slice, false},
		"inter":               {message.VideoFrameTypeInterFrame, slice, false},
	} {
		p, err := d.demux(video(tc.frameType, tc.au), time.Now())
		if err != nil || p == nil {
			t.Fatalf("%s: %v, %v", name, p, err)
		}
		if p.Keyframe != tc.want || p.Session != 7 {
			t.Errorf("%s: keyframe = %v", name, p.Keyframe)
		}
	}
}

func TestPacketsKeepTheConfigurationInForce(t *testing.T) {
	d := &demuxer{}
	first := videoConfig()
	_, _ = d.demux(first, time.Now())
	a, _ := d.demux(video(message.VideoFrameTypeKeyFrame, idr), time.Now())
	b, _ := d.demux(video(message.VideoFrameTypeInterFrame, slice), time.Now())

	second := videoConfig()
	_, _ = d.demux(second, time.Now())
	c, _ := d.demux(video(message.VideoFrameTypeKeyFrame, idr), time.Now())

	if a.Config != b.Config {
		t.Error("unchanged configuration should be shared")
	}
	if a.Config.Video != first || c.Config.Video != second {
		t.Error("buffered packet lost its original configuration")
	}
}

func TestUnsupportedCodecs(t *testing.T) {
	for name, msg := range map[string]message.Message{
		"h265":     &message.Video{Codec: message.CodecH265, FrameType: message.VideoFrameTypeKeyFrame},
		"enhanced": &message.VideoExCodedFrames{},
		"mp3":      &message.Audio{Codec: message.CodecMPEG1Audio},
	} {
		if _, err := (&demuxer{}).demux(msg, time.Now()); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := (&demuxer{}).demux(&message.VideoExSequenceStart{}, time.Now()); !errors.Is(err, errEnhanced) {
		t.Errorf("err = %v", err)
	}
}
