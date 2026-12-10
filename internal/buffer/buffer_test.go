package buffer

import (
	"sync"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// fill appends one packet every 100 ms with a keyframe every second.
func fill(b *Buffer, from, to, size int) {
	for i := from; i < to; i++ {
		b.Append(&media.Packet{
			Kind:     media.KindVideo,
			Keyframe: i%10 == 0,
			Data:     make([]byte, size),
			Arrival:  t0.Add(time.Duration(i) * 100 * time.Millisecond),
		})
	}
}

func TestAgeEvictionKeepsAtLeastMaxAgeAndStartsOnKeyframe(t *testing.T) {
	b := New(Limits{MaxAge: 5 * time.Second, MaxBytes: 1 << 30})
	fill(b, 0, 205, 10)

	s := b.Stats()
	if s.Duration < 5*time.Second || s.Duration > 6*time.Second {
		t.Errorf("retained %v, want between 5s and 6s", s.Duration)
	}
	if head := b.Get(b.First()); !head.IsVideoKeyframe() {
		t.Error("oldest packet is not a keyframe")
	}
	if s.ByteLimited {
		t.Error("age eviction reported as memory limited")
	}
}

func TestByteLimitIsHard(t *testing.T) {
	b := New(Limits{MaxAge: time.Hour, MaxBytes: 2500})
	fill(b, 0, 100, 100)

	s := b.Stats()
	if s.Bytes > 2500 {
		t.Errorf("bytes = %d, exceeds the limit", s.Bytes)
	}
	if !s.ByteLimited {
		t.Error("expected ByteLimited")
	}
	if s.Bytes != int64(s.Packets*100) {
		t.Errorf("byte accounting drifted: %d bytes for %d packets", s.Bytes, s.Packets)
	}
}

func TestByteLimitSmallerThanOneGroupOfPictures(t *testing.T) {
	b := New(Limits{MaxAge: time.Hour, MaxBytes: 300})
	fill(b, 0, 55, 100)

	if s := b.Stats(); s.Bytes > 300 || s.Packets == 0 {
		t.Errorf("unexpected contents: %+v", s)
	}
}

func TestSequenceNumbersSurviveEvictionAndCompaction(t *testing.T) {
	b := New(Limits{MaxAge: 2 * time.Second, MaxBytes: 1 << 30})
	fill(b, 0, 5000, 1)

	first := b.First()
	if first == 0 {
		t.Fatal("nothing was evicted")
	}
	for seq := first; seq < 5000; seq++ {
		p := b.Get(seq)
		if p == nil {
			t.Fatalf("seq %d missing", seq)
		}
		if want := t0.Add(time.Duration(seq) * 100 * time.Millisecond); !p.Arrival.Equal(want) {
			t.Fatalf("seq %d returned the wrong packet", seq)
		}
	}
	if b.Get(first-1) != nil || b.Get(5000) != nil {
		t.Error("out of range access returned a packet")
	}
}

func TestKeyframeLookup(t *testing.T) {
	b := New(Limits{MaxAge: time.Hour, MaxBytes: 1 << 30})
	fill(b, 0, 35, 1)

	seq, p, ok := b.KeyframeSince(t0.Add(1100 * time.Millisecond))
	if !ok || seq != 20 || !p.IsVideoKeyframe() {
		t.Errorf("KeyframeSince = %d, %v; want 20", seq, ok)
	}
	if seq, _, _ := b.KeyframeSince(t0.Add(2 * time.Second)); seq != 20 {
		t.Errorf("KeyframeSince at the exact arrival = %d, want 20", seq)
	}
	if _, _, ok := b.KeyframeSince(t0.Add(time.Hour)); ok {
		t.Error("found a keyframe in the future")
	}
	if seq, ok := b.KeyframeFrom(11); !ok || seq != 20 {
		t.Errorf("KeyframeFrom(11) = %d, %v; want 20", seq, ok)
	}
}

func TestConcurrentAccess(t *testing.T) {
	b := New(Limits{MaxAge: time.Second, MaxBytes: 1 << 20})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		fill(b, 0, 2000, 10)
	}()
	go func() {
		defer wg.Done()
		for range 2000 {
			b.Get(b.First())
			b.Stats()
			b.KeyframeSince(t0)
		}
	}()
	wg.Wait()
}

func TestMeasuresFrameIntervalFromRoundedTimestamps(t *testing.T) {
	b := New(Limits{MaxAge: time.Minute, MaxBytes: 1 << 20})
	start := time.Now()
	for i := range 200 {
		// 30 fps as carried by RTMP: 0, 33, 66, 100 ms
		dts := (time.Duration(i) * time.Second / 30).Truncate(time.Millisecond)
		b.Append(&media.Packet{Kind: media.KindVideo, DTS: dts, Arrival: start.Add(dts)})
	}
	if _, frame := b.Source(); (frame - time.Second/30).Abs() > 100*time.Microsecond {
		t.Errorf("frame interval = %v, want %v", frame, time.Second/30)
	}
}
