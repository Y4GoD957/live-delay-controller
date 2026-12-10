package delay

import (
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

const (
	defaultFrameDuration = 33 * time.Millisecond
	maxFrameDuration     = 100 * time.Millisecond
	// maxCatchUp bounds the extra wait at a cut that brings output timestamps
	// back towards the wall clock when they are ahead of it.
	maxCatchUp = 50 * time.Millisecond
)

// timeline maps ingest timestamps to output timestamps. Audio and video share
// one offset, which preserves their synchronization.
type timeline struct {
	offset   time.Duration
	started  bool
	anchor   time.Time     // wall clock instant of output timestamp zero
	maxDTS   time.Duration // highest DTS sent, either stream
	lastEmit time.Time     // when maxDTS was sent
	maxPTS   time.Duration // highest video PTS sent
	lastDTS  [3]time.Duration
	sent     [3]bool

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

// earliest is the first instant at which to jump to k.
//
// At the least, as much time must have passed since the last packet as the
// timestamps will advance (a few frames), otherwise every jump would push them
// further ahead of the wall clock. If they are already ahead, because the source
// sent faster than real time, the wait grows by at most maxCatchUp: the lead is
// recovered over several jumps and never turns into a large added delay.
func (t *timeline) earliest(k *media.Packet) time.Time {
	if !t.started {
		return time.Time{}
	}
	target := t.minTarget(k)
	soonest := t.lastEmit.Add(target - t.maxDTS)
	onTime := t.anchor.Add(target)

	switch {
	case onTime.Before(soonest):
		return soonest
	case onTime.After(soonest.Add(maxCatchUp)):
		return soonest.Add(maxCatchUp)
	}
	return onTime
}

// onGrid moves target forward, by less than a frame, so that k is presented a
// whole number of frames after what was last sent. Decoders that work at a
// constant frame rate would otherwise round neighbouring frames of the new
// segment onto the same instant and drop them.
func (t *timeline) onGrid(k *media.Packet, target, frame time.Duration) time.Duration {
	if frame <= 0 {
		return target
	}
	ahead := target + k.PTSOffset - t.maxPTS
	// a millisecond past a grid position is timestamp rounding, not a new frame
	frames := (ahead + frame - time.Millisecond - 1) / frame
	return (t.maxPTS + frames*frame - k.PTSOffset).Round(time.Millisecond)
}

// rebase recomputes the offset when playback jumps to the keyframe k, in a
// stream with the given frame interval. The new position follows the wall clock,
// never going below minTarget.
func (t *timeline) rebase(k *media.Packet, now time.Time, frame time.Duration) {
	var target time.Duration
	if t.started {
		lowest := t.minTarget(k)
		target = max(now.Sub(t.anchor).Truncate(time.Millisecond), lowest)
		target = max(t.onGrid(k, target, frame), lowest)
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

	t.lastDTS[p.Kind] = dts
	t.sent[p.Kind] = true
	if !t.started {
		t.anchor = now.Add(-dts)
	}
	if !t.started || dts >= t.maxDTS {
		t.started = true
		t.maxDTS = dts
		t.lastEmit = now
	}

	if p.Kind == media.KindVideo {
		if d := p.DTS - t.srcVideo; d > 0 && d <= maxFrameDuration {
			t.frame = d
		}
		t.srcVideo = p.DTS
		t.maxPTS = max(t.maxPTS, dts+p.PTSOffset)
	}

	return dts, clamped
}
