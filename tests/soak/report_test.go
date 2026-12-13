package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAnInterruptedRunIsNeverPassed(t *testing.T) {
	for _, c := range []struct {
		finished   bool
		reason     string
		violations int
		want       string
	}{
		{true, "", 0, statusPassed},
		{true, "low memory", 0, statusInterrupted},
		{false, "stop file", 0, statusInterrupted},
		{false, "", 0, statusRunning},
		{true, "", 2, statusFailed},
		{true, "low memory", 1, statusFailed},
	} {
		if got := verdict(c.finished, c.reason, c.violations); got != c.want {
			t.Errorf("verdict(%v, %q, %d) = %s, want %s", c.finished, c.reason, c.violations, got, c.want)
		}
	}
}

func TestPartialReportIsWritten(t *testing.T) {
	dir := t.TempDir()
	s := summary{Status: statusInterrupted, StopReason: "available RAM fell to 500 MB", Planned: "30m0s", Sampled: "12m35s"}
	if err := s.write(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got summary
	if err := json.Unmarshal(data, &got); err != nil || got.Status != statusInterrupted || got.StopReason == "" {
		t.Fatalf("%v %+v", err, got)
	}
	md, err := os.ReadFile(filepath.Join(dir, "summary.md"))
	if err != nil || !strings.Contains(string(md), "INTERRUPTED") || !strings.Contains(string(md), "available RAM") {
		t.Fatalf("%v\n%s", err, md)
	}
}

func TestResourceGuards(t *testing.T) {
	l := limits{MinAvailableMB: 700, MinCommitMB: 2000, MaxEngineMB: 900}
	ok := system{AvailableMB: 3000, CommitHeadroomMB: 6000}
	if r := guard(ok, 200, l); r != "" {
		t.Errorf("stopped a healthy run: %s", r)
	}
	for name, r := range map[string]string{
		"RAM":    guard(system{AvailableMB: 600, CommitHeadroomMB: 6000}, 200, l),
		"commit": guard(system{AvailableMB: 3000, CommitHeadroomMB: 1000}, 200, l),
		"engine": guard(ok, 1000, l),
	} {
		if r == "" {
			t.Errorf("%s limit ignored", name)
		}
	}

	need := estimateMemory(6e6, 1280, 720, 2*time.Minute)
	if need.BufferMB < 85 || need.BufferMB > 92 {
		t.Errorf("6 Mbps for 120 s = %.0f MB", need.BufferMB)
	}
	if p := preflight(ok, 10000, need, l, nil); len(p) != 0 {
		t.Errorf("refused a capable computer: %v", p)
	}
	if p := preflight(system{AvailableMB: 900, CommitHeadroomMB: 1000}, 100, need, l, []string{"OBS Studio"}); len(p) != 4 {
		t.Errorf("want 4 problems, got %v", p)
	}
}

func TestTrendSeparatesGrowth(t *testing.T) {
	var samples []sample
	for i := range 100 {
		// 36 s apart, growing 1 MB per sample: 100 MB per hour
		samples = append(samples, sample{Seconds: float64(i * 36), PrivateMB: 200 + float64(i)})
	}
	tr := trendOf(samples, func(s sample) float64 { return s.PrivateMB })
	if tr.PerHour < 99 || tr.PerHour > 101 || tr.Last <= tr.First {
		t.Errorf("%+v", tr)
	}
	if got := len(steady(samples, 1800)); got != 50 {
		t.Errorf("steady samples = %d", got)
	}
}

func TestSkewIgnoresPausesButNotLostSync(t *testing.T) {
	var m skewMeter
	feed := func(from, to, audioOffset time.Duration) {
		for at := from; at < to; at += 33 * time.Millisecond {
			m.add(true, at)
			m.add(false, at+audioOffset)
		}
	}
	feed(0, time.Second, 0)
	feed(6*time.Second, 7*time.Second, 0) // five seconds of silence
	if m.worst > 50*time.Millisecond {
		t.Errorf("a pause counted as %v of skew", m.worst)
	}
	feed(7*time.Second, 8*time.Second, -2*time.Second)
	if m.worst < 1900*time.Millisecond {
		t.Errorf("audio two seconds behind measured as %v", m.worst)
	}
}

func TestOffGridStepsAreFound(t *testing.T) {
	frame := time.Second / 60
	for _, step := range []time.Duration{16 * time.Millisecond, 17 * time.Millisecond, 33 * time.Millisecond, 5 * time.Second} {
		if offGrid(step, frame) {
			t.Errorf("%v reported as off the grid", step)
		}
	}
	for _, step := range []time.Duration{8 * time.Millisecond, 25 * time.Millisecond, 5008 * time.Millisecond} {
		if !offGrid(step, frame) {
			t.Errorf("%v accepted as whole frames", step)
		}
	}
}

func TestDecoderProgressIsRead(t *testing.T) {
	if got := lastFrame("frame=10\nfps=60\nprogress=continue\nframe=250\nprogress=end\n"); got != 250 {
		t.Errorf("frames = %d", got)
	}
}

func TestOnlyTheClosingDecoderLineIsExpected(t *testing.T) {
	during := "[h264] corrupt\n"
	closing := "[in#0/flv] Error during demuxing: I/O error\n"
	if got := decoderErrors(closing, 0); len(got) != 0 {
		t.Errorf("closing line counted: %v", got)
	}
	if got := decoderErrors(during+closing+"[null] non monotonically increasing dts\n", len(during)); len(got) != 2 {
		t.Errorf("want 2 errors, got %v", got)
	}
	if got := decoderErrors(closing, -1); len(got) != 1 {
		t.Errorf("an I/O error before any removal was ignored: %v", got)
	}
}

func TestPacingDriftSeesABurst(t *testing.T) {
	var p pacer
	start := time.Now()
	p.drift(0, start)
	if d := p.drift(time.Second, start.Add(time.Second)); d != 0 {
		t.Errorf("real time measured as %v of drift", d)
	}
	if d := p.drift(6*time.Second, start.Add(2*time.Second)); d != 4*time.Second {
		t.Errorf("drift of a burst = %v", d)
	}
}

// The decoder-side check must stay quiet on a normal 60 fps stream whose
// timestamps are whole milliseconds, and find frames that share a slot.
func TestSharedSlotsAreFound(t *testing.T) {
	frame := time.Second / 60
	var ok slotTracker
	for i := range 600 {
		pts := (time.Duration(i) * time.Second / 60).Round(time.Millisecond) + 50*time.Millisecond
		if ok.add(pts, frame) {
			t.Fatalf("frame %d of a regular stream shares a slot", i)
		}
	}
	// a segment that continues half a frame off the grid the stream began on: about
	// every third frame then falls into the slot of its neighbour
	var off slotTracker
	shared := 0
	for i := range 600 {
		pts := (time.Duration(i) * time.Second / 60).Round(time.Millisecond)
		if i >= 100 {
			pts = (time.Duration(i)*time.Second/60 + frame/2).Round(time.Millisecond)
		}
		if off.add(pts, frame) {
			shared++
		}
	}
	if shared < 100 {
		t.Errorf("only %d of 500 frames half a frame off the grid were found sharing a slot", shared)
	}
}

func TestAnExcursionIsReportedOnceEachWay(t *testing.T) {
	var e episode
	var changes []bool
	for _, v := range []time.Duration{0, 600, 900, 400, 100, 0} {
		changes = append(changes, e.add(v*time.Millisecond, 500*time.Millisecond, 250*time.Millisecond))
	}
	if want := []bool{false, true, false, false, true, false}; !slices.Equal(changes, want) {
		t.Errorf("changes = %v, want %v", changes, want)
	}
}
