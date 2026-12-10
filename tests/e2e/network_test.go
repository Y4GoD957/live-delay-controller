package e2e

import (
	"crypto/tls"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
)

func TestRTMPSDestination(t *testing.T) {
	requireFFmpeg(t)
	serverTLS, clientTLS := testCertificate(t)
	h := newHarness(t, func(o *app.Options) { o.Retry.TLSConfig = clientTLS })

	ln, err := tls.Listen("tcp", "127.0.0.1:0", serverTLS)
	if err != nil {
		t.Fatal(err)
	}
	secure := serveRecorder(t, ln, 0)

	h.add("secure", "rtmps://"+ln.Addr().String()+"/live")
	h.pipeline.Outputs.Start()
	h.publish()
	time.Sleep(6 * time.Second)

	h.change(3*time.Second, 6*time.Second)
	h.expectDelay(secure, 3*time.Second)
	h.change(0, 5*time.Second)
	h.expectDelay(secure, 0)

	if st := h.status("secure"); st.Connections != 1 || st.Dropped != 0 || st.State != output.StateConnected {
		t.Errorf("status = %+v", st)
	}
	_, _, packets := secure.snapshot()
	h.checkStream(packets)
}

func TestUntrustedCertificateIsRefused(t *testing.T) {
	requireFFmpeg(t)
	serverTLS, _ := testCertificate(t)
	h := newHarness(t) // system roots only

	ln, err := tls.Listen("tcp", "127.0.0.1:0", serverTLS)
	if err != nil {
		t.Fatal(err)
	}
	secure := serveRecorder(t, ln, 0)

	h.add("secure", "rtmps://"+ln.Addr().String()+"/live")
	h.pipeline.Outputs.Start()
	time.Sleep(2 * time.Second)

	st := h.status("secure")
	if st.Connections != 0 || !strings.Contains(st.LastError, "certificate") {
		t.Errorf("status = %+v", st)
	}
	if sessions, _, _ := secure.snapshot(); sessions != 0 {
		t.Error("published over an untrusted connection")
	}
}

func TestStalledDestinationDoesNotBlockOthers(t *testing.T) {
	requireFFmpeg(t)
	h := newHarness(t)

	healthy := newRecorder(t, "127.0.0.1:0")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stalled := serveRecorder(t, ln, 60)

	h.add("healthy", healthy.url())
	h.add("stalled", stalled.url())
	h.pipeline.Outputs.Start()
	h.publish()
	time.Sleep(25 * time.Second)

	st := h.status("stalled")
	t.Logf("stalled: state=%s connections=%d dropped=%d error=%q", st.State, st.Connections, st.Dropped, st.LastError)
	if st.Dropped == 0 && st.LastError == "" && st.Connections < 2 {
		t.Errorf("the stall was never noticed: %+v", st)
	}

	ok := h.status("healthy")
	if ok.Connections != 1 || ok.Dropped != 0 {
		t.Errorf("healthy destination affected: %+v", ok)
	}
	_, _, packets := healthy.snapshot()
	for i := 1; i < len(packets); i++ {
		if gap := packets[i].at.Sub(packets[i-1].at); gap > 500*time.Millisecond {
			t.Errorf("healthy destination stalled for %v", gap)
		}
	}
	lo, hi := h.measuredDelay(healthy)
	if hi > 300*time.Millisecond {
		t.Errorf("healthy destination fell behind: %v..%v", lo, hi)
	}

	start := time.Now()
	h.pipeline.Outputs.Stop()
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("stopping took %v with a stalled destination", took)
	} else {
		t.Logf("stop took %v", took.Round(time.Millisecond))
	}
}
