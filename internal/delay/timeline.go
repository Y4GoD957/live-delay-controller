package delay

import (
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

const (
	defaultFrameDuration = 33 * time.Millisecond
	maxFrameDuration     = 100 * time.Millisecond
)

// timeline maps ingest timestamps to output timestamps. Audio and video share
// one offset, which preserves their synchronization.
type timeline struct {
	offset  time.Duration
	started bool
	anchor  time.Time     // wall clock instant of output timestamp zero
	maxDTS  time.Duration // highest DTS sent, either stream
	maxPTS  time.Duration // highest video PTS sent
	lastDTS [3]time.Duration
	sent    [3]bool

	frame    time.Duration // video frame interval measured on the source
	srcVideo time.Duration // source DTS of the last video packet
}

// minTarget is the lowest output DTS the keyframe k may take: a full frame after
// what was already sent, both in decoding and in presentation order.
func (t *timeline) minTarget(k *media.Packet) time.Duration {
	gap := t.frame
	if gap == 0 {
		gap = defaultFrameDuration
	}
	gap += time.Millisecond // RTMP timestamps are whole milliseconds

	return max(t.maxDTS+time.Millisecond, t.lastDTS[media.KindVideo]+gap, t.maxPTS+gap-k.PTSOffset)
}

// earliest is the first instant at which a jump to k keeps the output timeline
// in step with the wall clock. Jumping sooner would push timestamps ahead of it
// by an amount that repeated jumps would accumulate.
func (t *timeline) earliest(k *media.Packet) time.Time {
	if !t.started {
		return time.Time{}
	}
	return t.anchor.Add(t.minTarget(k))
}

// rebase recomputes the offset when playback jumps to the keyframe k. The new
// position follows the wall clock, never going below minTarget.
func (t *timeline) rebase(k *media.Packet, now time.Time) {
	var target time.Duration
	if t.started {
		target = max(now.Sub(t.anchor).Truncate(time.Millisecond), t.minTarget(k))
	}
	t.offset = target - k.DTS
	t.srcVideo = k.DTS
}

// stamp returns the output DTS for p, strictly increasing within each stream.
// The second result is true when the value had to be adjusted to stay monotonic.
func (t *timeline) stamp(p *media.Packet, now time.Time) (time.Duration, bool) {
	dts := p.DTS + t.offset
	clamped := false
	if t.sent[p.Kind] && dts <= t.lastDTS[p.Kind] {
		dts = t.lastDTS[p.Kind] + time.Millisecond
		clamped = true
	}

	if !t.started {
		t.started = true
		t.anchor = now.Add(-dts)
	}
	t.lastDTS[p.Kind] = dts
	t.sent[p.Kind] = true
	t.maxDTS = max(t.maxDTS, dts)

	if p.Kind == media.KindVideo {
		if d := p.DTS - t.srcVideo; d > 0 && d <= maxFrameDuration {
			t.frame = d
		}
		t.srcVideo = p.DTS
		t.maxPTS = max(t.maxPTS, dts+p.PTSOffset)
	}

	return dts, clamped
}
