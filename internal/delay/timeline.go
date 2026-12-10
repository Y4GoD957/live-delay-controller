package delay

import (
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// timeline maps ingest timestamps to output timestamps. Audio and video share
// one offset, which preserves their synchronization.
type timeline struct {
	offset   time.Duration
	started  bool
	maxDTS   time.Duration // highest DTS sent, either stream
	maxPTS   time.Duration // highest video PTS sent
	lastDTS  [3]time.Duration
	sent     [3]bool
	lastEmit time.Time
}

// rebase recomputes the offset so that output continues from the last packet
// sent when playback jumps to the keyframe k. The new timestamps advance with
// the wall clock, and k is never presented before a frame already sent.
func (t *timeline) rebase(k *media.Packet, now time.Time) {
	var target time.Duration
	if t.started {
		target = t.maxDTS + max(now.Sub(t.lastEmit).Truncate(time.Millisecond), time.Millisecond)
		target = max(target, t.maxPTS+time.Millisecond-k.PTSOffset)
	}
	t.offset = target - k.DTS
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

	t.lastDTS[p.Kind] = dts
	t.sent[p.Kind] = true
	t.maxDTS = max(t.maxDTS, dts)
	if p.Kind == media.KindVideo {
		t.maxPTS = max(t.maxPTS, dts+p.PTSOffset)
	}
	t.started = true
	t.lastEmit = now

	return dts, clamped
}
