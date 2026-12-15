// Package buffer implements the bounded circular buffer of compressed packets.
package buffer

import (
	"sort"
	"sync"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// byteLimitMemory is how long after a size-driven eviction the buffer still
// reports itself as limited by memory.
const byteLimitMemory = 30 * time.Second

// preciseFrames is the run after which the average frame interval is within a few
// microseconds, although each timestamp is a whole millisecond.
const preciseFrames = 300

// Limits bounds the buffer. Both must be positive.
type Limits struct {
	MaxAge   time.Duration // content at least this old is retained, older is evicted
	MaxBytes int64         // hard cap on payload bytes
}

// Stats is a snapshot of the buffer contents.
type Stats struct {
	Packets     int
	Bytes       int64
	MaxBytes    int64
	Duration    time.Duration // arrival span of the retained packets
	ByteLimited bool          // retention was recently cut short by MaxBytes
}

// Buffer stores packets in arrival order. Every packet has a sequence number
// that stays valid until the packet is evicted, so readers keep their own
// position independently of the writer. It is safe for concurrent use.
type Buffer struct {
	mu            sync.Mutex
	limits        Limits
	items         queue[*media.Packet]
	keys          queue[uint64] // sequence numbers of retained video keyframes
	first         uint64        // sequence number of the oldest retained packet
	bytes         int64
	lastByteEvict time.Time
	newestVideo   *media.Packet
	frame         time.Duration // average video frame interval
	runStart      time.Duration // DTS where the current averaging run began
	runFrames     int
	precise       time.Duration // average over a run long enough to tell common rates apart
	updated       chan struct{}
}

// New returns an empty buffer.
func New(limits Limits) *Buffer {
	return &Buffer{limits: limits, updated: make(chan struct{}, 1)}
}

// Updated receives a value after packets are appended. Notifications coalesce.
func (b *Buffer) Updated() <-chan struct{} {
	return b.updated
}

// Append adds a packet and evicts whatever exceeds the limits. Arrival times
// must not decrease between calls.
func (b *Buffer) Append(p *media.Packet) {
	b.mu.Lock()
	seq := b.first + uint64(b.items.len())
	b.items.push(p)
	b.bytes += int64(len(p.Data))
	if p.IsVideoKeyframe() {
		b.keys.push(seq)
	}
	if p.Kind == media.KindVideo {
		b.measureFrame(p)
	}
	b.evict(p.Arrival)
	b.mu.Unlock()

	select {
	case b.updated <- struct{}{}:
	default:
	}
}

// measureFrame averages the frame interval over many frames, because RTMP
// timestamps are whole milliseconds. Gaps and new sessions restart the run.
func (b *Buffer) measureFrame(p *media.Packet) {
	v := b.newestVideo
	b.newestVideo = p
	if v == nil || v.Session != p.Session || p.DTS <= v.DTS || p.DTS-v.DTS > 100*time.Millisecond {
		b.runStart, b.runFrames = p.DTS, 0
		return
	}
	b.runFrames++
	if b.frame == 0 || b.runFrames >= 30 {
		b.frame = (p.DTS - b.runStart) / time.Duration(b.runFrames)
	}
	if b.runFrames >= preciseFrames {
		b.precise = (p.DTS - b.runStart) / time.Duration(b.runFrames)
	}
	if b.runFrames >= 600 {
		b.runStart, b.runFrames = p.DTS, 0
	}
}

// evict removes whole groups of pictures from the front so that the oldest
// packet stays a keyframe whenever possible.
func (b *Buffer) evict(now time.Time) {
	for b.items.len() > 1 {
		head := b.items.at(0)
		nextKey, hasNextKey := b.keyAfter(b.first)
		overBytes := b.bytes > b.limits.MaxBytes

		var upTo uint64
		switch {
		case hasNextKey && (overBytes || now.Sub(b.items.at(int(nextKey-b.first)).Arrival) >= b.limits.MaxAge):
			upTo = nextKey
		case overBytes:
			upTo = b.first + 1
		case !head.IsVideoKeyframe() && now.Sub(head.Arrival) > b.limits.MaxAge:
			upTo = b.first + 1
		default:
			return
		}

		if overBytes {
			b.lastByteEvict = now
		}
		for b.first < upTo {
			b.bytes -= int64(len(b.items.at(0).Data))
			b.items.pop()
			b.first++
		}
		for b.keys.len() > 0 && b.keys.at(0) < b.first {
			b.keys.pop()
		}
	}
}

func (b *Buffer) keyAfter(seq uint64) (uint64, bool) {
	i := sort.Search(b.keys.len(), func(i int) bool { return b.keys.at(i) > seq })
	if i == b.keys.len() {
		return 0, false
	}
	return b.keys.at(i), true
}

// Get returns the packet with the given sequence number, or nil if it has been
// evicted or not written yet.
func (b *Buffer) Get(seq uint64) *media.Packet {
	b.mu.Lock()
	defer b.mu.Unlock()

	if seq < b.first || seq >= b.first+uint64(b.items.len()) {
		return nil
	}
	return b.items.at(int(seq - b.first))
}

// Source describes the stream currently arriving: its newest video packet, nil
// before any, and the measured frame interval, zero if unknown.
func (b *Buffer) Source() (*media.Packet, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.newestVideo, b.frame
}

// PreciseFrame is the frame interval measured over enough frames to distinguish
// rates such as 60 and 59.94, or zero before there were that many.
func (b *Buffer) PreciseFrame() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.precise
}

// First returns the sequence number of the oldest retained packet.
func (b *Buffer) First() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.first
}

// KeyframeSince returns the oldest video keyframe that arrived at or after t.
func (b *Buffer) KeyframeSince(t time.Time) (uint64, *media.Packet, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	i := sort.Search(b.keys.len(), func(i int) bool {
		return !b.items.at(int(b.keys.at(i) - b.first)).Arrival.Before(t)
	})
	if i == b.keys.len() {
		return 0, nil, false
	}
	seq := b.keys.at(i)
	return seq, b.items.at(int(seq - b.first)), true
}

// KeyframeFrom returns the first video keyframe with sequence number >= seq.
func (b *Buffer) KeyframeFrom(seq uint64) (uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	i := sort.Search(b.keys.len(), func(i int) bool { return b.keys.at(i) >= seq })
	if i == b.keys.len() {
		return 0, false
	}
	return b.keys.at(i), true
}

// Stats returns a snapshot of the buffer.
func (b *Buffer) Stats() Stats {
	b.mu.Lock()
	defer b.mu.Unlock()

	s := Stats{Packets: b.items.len(), Bytes: b.bytes, MaxBytes: b.limits.MaxBytes}
	if n := b.items.len(); n > 0 {
		newest := b.items.at(n - 1).Arrival
		s.Duration = newest.Sub(b.items.at(0).Arrival)
		s.ByteLimited = !b.lastByteEvict.IsZero() && newest.Sub(b.lastByteEvict) < byteLimitMemory
	}
	return s
}
