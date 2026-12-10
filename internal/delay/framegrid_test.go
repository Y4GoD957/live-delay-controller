package delay

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/buffer"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// stream is a publisher as OBS or FFmpeg produce it: timestamps rounded to whole
// milliseconds, AAC audio on its own clock and, optionally, two B-frames between
// reference frames, which are decoded out of presentation order.
type stream struct {
	fps     float64
	gop     int // frames
	bframes bool
}

func milliseconds(seconds float64) time.Duration {
	return time.Duration(math.Round(seconds*1000)) * time.Millisecond
}

func (s stream) video(n int) *media.Packet {
	i := n % s.gop
	offset := 0
	if s.bframes {
		// decode order I P B B P B B: the keyframe is presented one frame
		// later than decoded, each P three frames later, B-frames at once
		switch {
		case i == 0:
			offset = 1
		case (i-1)%3 == 0:
			offset = 3
		}
	}
	dts := milliseconds(float64(n) / s.fps)
	return &media.Packet{
		Kind: media.KindVideo, Session: 1, DTS: dts, Keyframe: i == 0,
		PTSOffset: milliseconds(float64(n+offset)/s.fps) - dts, Data: []byte{0},
	}
}

func TestCutsStayOnTheFrameGridForAnyEncoder(t *testing.T) {
	const aac = 1024.0 / 48000
	for _, fps := range []float64{24, 25, 30000.0 / 1001, 30, 50, 60000.0 / 1001, 60, 120} {
		for _, keyframes := range []float64{1, 2, 4} { // seconds
			for _, bframes := range []bool{false, true} {
				gop := int(math.Round(fps * keyframes))
				if bframes {
					gop = 1 + (gop-1)/3*3 // closed groups
				}
				src := stream{fps: fps, gop: gop, bframes: bframes}
				t.Run(fmt.Sprintf("%.2ffps_%gs_bframes=%t", fps, keyframes, bframes), func(t *testing.T) {
					checkFrameGrid(t, src, aac)
				})
			}
		}
	}
}

func checkFrameGrid(t *testing.T, src stream, audioSeconds float64) {
	buf := buffer.New(buffer.Limits{MaxAge: time.Minute, MaxBytes: 1 << 30})
	engine := New(buf, 30*time.Second, t0)

	var sent []Frame
	video, audio, changes := 0, 0, 0
	next := 12 * time.Second
	for at := time.Duration(0); at < 90*time.Second; at += time.Millisecond {
		now := t0.Add(at)
		for src.video(video).DTS <= at {
			p := src.video(video)
			p.Arrival = now
			buf.Append(p)
			video++
		}
		for milliseconds(float64(audio)*audioSeconds) <= at {
			buf.Append(&media.Packet{Kind: media.KindAudio, Session: 1, DTS: milliseconds(float64(audio) * audioSeconds), Data: []byte{0}, Arrival: now})
			audio++
		}
		if at >= next {
			// instants unrelated to frame or keyframe boundaries
			d := []time.Duration{3, 0, 7, 2, 10, 5}[changes%6] * time.Second
			if err := engine.SetDelay(d, now); err != nil {
				t.Fatal(err)
			}
			changes++
			next += 5*time.Second + time.Duration(changes*13)*time.Millisecond
		}
		frames, _ := engine.Poll(now)
		sent = append(sent, frames...)
	}

	frame := float64(time.Second) / src.fps
	var last [3]time.Duration
	var seen [3]bool
	var maxPTS, offset time.Duration
	var previous *media.Packet
	jumps := 0
	for i, f := range sent {
		p := f.Packet
		if seen[p.Kind] && f.DTS <= last[p.Kind] {
			t.Fatalf("packet %d: DTS of stream %d went from %v to %v", i, p.Kind, last[p.Kind], f.DTS)
		}
		last[p.Kind], seen[p.Kind] = f.DTS, true

		if p.Kind == media.KindAudio {
			if previous != nil && f.DTS-p.DTS != offset {
				t.Fatalf("packet %d: audio offset %v, video offset %v", i, f.DTS-p.DTS, offset)
			}
			continue
		}
		pts := f.DTS + p.PTSOffset
		if previous != nil {
			jumped := p.DTS-previous.DTS > time.Duration(1.5*frame) || p.DTS < previous.DTS
			if jumped {
				jumps++
				if !p.Keyframe {
					t.Fatalf("packet %d: playback jumped without a keyframe", i)
				}
				frames := float64(pts-maxPTS) / frame
				if off := time.Duration(math.Abs(frames-math.Round(frames)) * frame); off > 2*time.Millisecond {
					t.Fatalf("packet %d: cut lands %v off the frame grid", i, off)
				}
				if frames < 0.9 {
					t.Fatalf("packet %d: cut presented %.2f frames after the previous picture", i, frames)
				}
			}
		}
		maxPTS = max(maxPTS, pts)
		offset, previous = f.DTS-p.DTS, p
	}
	if jumps < 8 {
		t.Fatalf("only %d cuts in %d changes: the case was not exercised", jumps, changes)
	}
	if st := engine.Status(t0.Add(90 * time.Second)); st.Clamps != 0 || st.Resyncs != 0 {
		t.Fatalf("timeline repairs: %+v", st)
	}
}
