package delay

import (
	"math"
	"time"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"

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

	// the frame grid of the output stream: the slots a decoder at a constant
	// frame rate counts from the first picture it received
	origin   time.Duration // PTS of the first video packet sent
	pictured bool
	period   float64 // exact frame period in nanoseconds, zero until known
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

// gridSlack is how far below the lowest target a grid position may be taken.
// minTarget keeps a millisecond of margin over the last frame step, which is
// itself a rounded value; honouring it to the letter would push every such cut
// off the grid, and the error would add up over the cuts (issue #48).
const gridSlack = 2 * time.Millisecond

// standardRates are the frame rates encoders are configured with.
var standardRates = []float64{24000.0 / 1001, 24, 25, 30000.0 / 1001, 30, 48, 50, 60000.0 / 1001, 60, 100, 120000.0 / 1001, 120, 144, 240}

// exactPeriod is the frame period in nanoseconds of the common rate that was
// declared or measured, or zero when neither is certain. Rates as close as 60 and
// 59.94 differ by 0.1 %, so only a match within half of that counts.
func exactPeriod(declared float64, measured time.Duration) float64 {
	if measured <= 0 {
		return 0
	}
	matches := func(fps float64) bool {
		return math.Abs(float64(time.Second)/fps-float64(measured)) < float64(measured)/2000
	}
	if declared >= 10 && declared <= 240 && matches(declared) {
		return float64(time.Second) / declared
	}
	for _, fps := range standardRates {
		if matches(fps) {
			return float64(time.Second) / fps
		}
	}
	return 0
}

// declaredRate is the frame rate the sequence parameter set states, or zero.
func declaredRate(c *media.Config) float64 {
	if c == nil || c.Video == nil || c.Video.AVCConfig == nil || len(c.Video.AVCConfig.SequenceParameterSets) == 0 {
		return 0
	}
	var sps h264.SPS
	if sps.Unmarshal(c.Video.AVCConfig.SequenceParameterSets[0].NALUnit) != nil {
		return 0
	}
	return sps.FPS()
}

// onGrid returns the target at which k is presented in a frame slot of the
// stream, no more than gridSlack below lowest and after every picture already
// sent. With an exact period the slots are counted from the first picture, so
// rounding never adds up; otherwise they are counted from the last one sent.
func (t *timeline) onGrid(k *media.Packet, target, lowest, frame time.Duration) time.Duration {
	origin, period := t.origin, t.period
	if period == 0 {
		if frame <= 0 {
			return target
		}
		origin, period = t.maxPTS, float64(frame)
	}
	slot := func(pts time.Duration) float64 { return float64(pts-origin) / period }
	// a millisecond past a grid position is timestamp rounding, not a new frame
	n := max(math.Ceil(slot(target+k.PTSOffset-time.Millisecond)), math.Round(slot(t.maxPTS))+1)
	for {
		at := (origin + time.Duration(math.Round(n*period)) - k.PTSOffset).Round(time.Millisecond)
		if at >= lowest-gridSlack && at > t.maxDTS && at > t.lastDTS[media.KindVideo] {
			return at
		}
		n++
	}
}

// rebase recomputes the offset when playback jumps to the keyframe k, in a
// stream with the given frame interval. The new position follows the wall clock,
// never going below minTarget.
func (t *timeline) rebase(k *media.Packet, now time.Time, frame, precise time.Duration) {
	if p := exactPeriod(declaredRate(k.Config), precise); p != 0 {
		t.period = p
	}
	var target time.Duration
	if t.started {
		lowest := t.minTarget(k)
		target = max(now.Sub(t.anchor).Truncate(time.Millisecond), lowest)
		target = t.onGrid(k, target, lowest, frame)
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
		if !t.pictured {
			t.origin, t.pictured = dts+p.PTSOffset, true
		}
		t.maxPTS = max(t.maxPTS, dts+p.PTSOffset)
	}

	return dts, clamped
}
