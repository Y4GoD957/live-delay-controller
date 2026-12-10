// Package media defines the compressed packets that flow through the pipeline.
package media

import (
	"time"

	"github.com/bluenviron/gortmplib/pkg/message"
)

// Kind identifies the elementary stream a packet belongs to.
type Kind uint8

// Packet kinds.
const (
	KindVideo Kind = iota + 1
	KindAudio
)

// Config is an immutable snapshot of everything a decoder needs before it can
// decode packets. A new value is created whenever any part changes.
type Config struct {
	Video    *message.Video    // H.264 sequence header (SPS/PPS)
	Audio    *message.Audio    // AAC AudioSpecificConfig
	Metadata *message.DataAMF0 // onMetaData, optional
}

// Packet is one H.264 access unit or one AAC frame. It is never modified after
// creation, so it can be shared between the buffer and every output.
type Packet struct {
	Kind      Kind
	Session   uint64        // ingest session; timestamps restart between sessions
	DTS       time.Duration // ingest decoding timestamp
	PTSOffset time.Duration // presentation minus decoding timestamp
	Keyframe  bool          // video IDR frame
	Data      []byte
	Arrival   time.Time
	Config    *Config
}

// IsVideoKeyframe reports whether decoding can start at this packet.
func (p *Packet) IsVideoKeyframe() bool {
	return p.Kind == KindVideo && p.Keyframe
}
