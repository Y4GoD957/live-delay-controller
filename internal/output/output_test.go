package output

import (
	"testing"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

var (
	key   = delay.Frame{Packet: &media.Packet{Kind: media.KindVideo, Keyframe: true}}
	inter = delay.Frame{Packet: &media.Packet{Kind: media.KindVideo}}
)

func connectedOutput(queueSize int) *Output {
	o := &Output{queue: make(chan delay.Frame, queueSize)}
	o.connected()
	return o
}

func TestJoiningSkipsToKeyframeWithoutCountingDrops(t *testing.T) {
	o := connectedOutput(8)
	o.Push(inter)
	o.Push(inter)
	o.Push(key)
	o.Push(inter)

	if st := o.Status(); st.Dropped != 0 || st.Queued != 2 {
		t.Errorf("status = %+v", st)
	}
}

func TestSlowOutputDropsUntilTheNextKeyframe(t *testing.T) {
	o := connectedOutput(2)
	o.Push(key)
	o.Push(inter)
	o.Push(inter) // queue full: dropped, and Push must not block

	<-o.queue
	o.Push(inter) // still unusable: its predecessor was lost
	o.Push(key)

	st := o.Status()
	if st.Dropped != 2 || st.Queued != 2 {
		t.Errorf("status = %+v", st)
	}
}

func TestFramesAreIgnoredWhileDisconnected(t *testing.T) {
	o := &Output{queue: make(chan delay.Frame, 2), status: Status{State: StateRetrying}}
	o.Push(key)
	if st := o.Status(); st.Queued != 0 || st.Dropped != 0 {
		t.Errorf("status = %+v", st)
	}
}

// Once the source has ended, a session the server drops is not opened again
// until there is something to send.
func TestSilenceIsOnlyTheEndOfFlowingMedia(t *testing.T) {
	o := &Output{queue: make(chan delay.Frame, 2), status: Status{State: StateRetrying}}
	if o.silent() {
		t.Error("an output that was never given media must keep trying to connect")
	}
	o.Push(key)
	if o.silent() {
		t.Error("media is flowing")
	}
	o.offered = o.offered.Add(-2 * silenceLimit)
	if !o.silent() {
		t.Error("the media stopped")
	}
}
