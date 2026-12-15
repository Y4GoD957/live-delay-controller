package e2e

import (
	"io"
	"net"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// valve forwards a publisher to the ingest and can hold what it sends, as a
// computer that stalls does: the publisher goes on, and everything it sent
// arrives at once afterwards.
type valve struct {
	mu   sync.Mutex
	open chan struct{}
}

func (v *valve) gate() chan struct{} {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.open
}

func (v *valve) stall(d time.Duration) {
	v.mu.Lock()
	v.open = make(chan struct{})
	v.mu.Unlock()
	time.Sleep(d)
	close(v.gate())
}

// behind starts a valve in front of rtmpURL and returns the address through it.
func behind(t *testing.T, rtmpURL string) (*valve, string) {
	t.Helper()
	u, err := url.Parse(rtmpURL)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	target := u.Host
	v := &valve{open: make(chan struct{})}
	close(v.open)

	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", target)
			if err != nil {
				client.Close()
				return
			}
			go func() {
				_, _ = io.Copy(client, server)
				client.Close()
			}()
			queue := make(chan []byte, 1<<14)
			go func() {
				defer close(queue)
				for {
					b := make([]byte, 32<<10)
					n, err := client.Read(b)
					if n > 0 {
						queue <- b[:n]
					}
					if err != nil {
						return
					}
				}
			}()
			go func() {
				defer server.Close()
				for b := range queue {
					<-v.gate()
					if _, err := server.Write(b); err != nil {
						client.Close()
						return
					}
				}
			}()
		}
	}()
	u.Host = ln.Addr().String()
	return v, u.String()
}

// lead is how far the video timestamps ran ahead of the clock, measured from the
// first packet after since: the most, and at the last packet.
func lead(packets []received, since time.Time) (worst, end time.Duration) {
	var first *received
	for i := range packets {
		p := &packets[i]
		if p.kind != media.KindVideo || p.at.Before(since) {
			continue
		}
		if first == nil {
			first = p
		}
		end = (p.dts - first.dts) - p.at.Sub(first.at)
		worst = max(worst, end)
	}
	return worst, end
}

// Issue #48: a protection change over the media of a stall left the output ahead
// of the clock for good.
func TestOutputReturnsToTheClockAfterAStall(t *testing.T) {
	requireFFmpeg(t)
	h := newHarness(t, withSlate)
	v, through := behind(t, h.rtmpURL)
	h.rtmpURL = through
	r := newRecorder(t, "127.0.0.1:0")
	h.add("a", r.url())
	h.pipeline.Outputs.Start()
	h.publish()

	h.protect(5 * time.Second)
	h.waitProtected(time.Minute)
	time.Sleep(3 * time.Second)
	since := time.Now()

	v.stall(2500 * time.Millisecond)
	// six seconds later, six seconds of delay starts inside what arrived at once
	time.Sleep(6 * time.Second)
	changed := h.protect(6 * time.Second)
	h.waitProtected(time.Minute)
	time.Sleep(20 * time.Second)

	status := h.pipeline.Engine.Status(time.Now())
	_, _, packets := r.snapshot()
	worst, end := lead(packets, since)
	t.Logf("lead %v at most, %v at the end; applied %v after %d recoveries",
		worst.Round(time.Millisecond), end.Round(time.Millisecond), status.Applied.Round(time.Millisecond), status.Recoveries)
	if status.Recoveries == 0 {
		t.Error("the stall did not have to be recovered from: the test proves nothing")
	}
	if worst > 400*time.Millisecond || end > 300*time.Millisecond {
		t.Errorf("output ran %v ahead of the clock, %v at the end", worst, end)
	}
	if status.Applied > 6500*time.Millisecond || status.Applied < 6*time.Second {
		t.Errorf("applied delay %v, requested 6s", status.Applied)
	}
	h.checkWindow(packets, changed, time.Now(), 5*time.Second)
	h.checkOneSession(r, "a")
}
