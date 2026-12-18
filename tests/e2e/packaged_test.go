package e2e

// The packaged executable, driven only through its API, between a real
// publisher and a local destination. The test sits between the two and keeps a
// copy of what the publisher sends, so the delay can be measured per packet.

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

type packaged struct {
	t              *testing.T
	api, token     string
	config, ingest string
}

func (p *packaged) call(method, path, body string, result any) error {
	req, err := http.NewRequest(method, "http://"+p.api+"/api/"+path, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	if method == "PUT" {
		req.Header.Set("If-Match", p.revision(path))
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		message, _ := io.ReadAll(res.Body)
		return &net.AddrError{Err: res.Status + " " + string(message), Addr: path}
	}
	if result == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(result)
}

// revision is what a change to path is made from.
func (p *packaged) revision(path string) string {
	req, err := http.NewRequest("GET", "http://"+p.api+"/api/"+path, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return ""
	}
	res.Body.Close()
	return res.Header.Get("ETag")
}

func (p *packaged) post(path, body string) {
	p.t.Helper()
	if err := p.call("POST", path, body, nil); err != nil {
		p.t.Fatal(err)
	}
}

func (p *packaged) status() (s control.Status) {
	p.t.Helper()
	if err := p.call("GET", "status", "", &s); err != nil {
		p.t.Fatal(err)
	}
	return s
}

func (p *packaged) wait(what string, timeout time.Duration, ok func(control.Status) bool) control.Status {
	p.t.Helper()
	start := time.Now()
	for {
		s := p.status()
		if ok(s) {
			p.t.Logf("%s after %v", what, time.Since(start).Round(10*time.Millisecond))
			return s
		}
		if time.Since(start) > timeout {
			p.t.Fatalf("%s: not within %v: %+v", what, timeout, s)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func startPackaged(t *testing.T, exe string, tray bool) *packaged {
	t.Helper()
	p := &packaged{t: t, api: freeAddr(t), ingest: freeAddr(t)}
	dir := t.TempDir()
	p.config = filepath.Join(dir, "config.json")
	writeJSONFile(t, p.config, map[string]any{"ingestAddress": p.ingest, "apiAddress": p.api})
	args := []string{"-config", p.config, "-no-hotkeys", "-no-window"}
	if !tray {
		args = append(args, "-no-tray")
	}
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// removes the fake key from the credential store as well
		var list []control.PlatformStatus
		if err := p.call("GET", "platforms", "", &list); err != nil {
			t.Error(err)
		}
		for _, platform := range list {
			if err := p.call("DELETE", "platforms/"+platform.ID, "", nil); err != nil {
				t.Error(err)
			}
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if token, err := os.ReadFile(filepath.Join(dir, "api-token")); err == nil {
			p.token = strings.TrimSpace(string(token))
			if p.call("GET", "health", "", nil) == nil {
				return p
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the application did not start")
		}
	}
}

// mirror forwards publishers to the application and copies what they send to
// the observer.
func mirror(t *testing.T, application, observer string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				to, err := net.Dial("tcp", application)
				if err != nil {
					t.Error(err)
					return
				}
				defer to.Close()
				copy, err := net.Dial("tcp", observer)
				if err != nil {
					t.Error(err)
					return
				}
				defer copy.Close()
				// both copies end when either side closes its connection
				go func() { _, _ = io.Copy(conn, to); conn.Close() }()
				go func() { _, _ = io.Copy(io.Discard, copy) }()
				_, _ = io.Copy(io.MultiWriter(to, copy), conn)
			}()
		}
	}()
	return ln.Addr().String()
}

// connectWebSocket enables the server of the portable OBS and points the
// application at it with a random password, forgotten again afterwards.
func connectWebSocket(t *testing.T, root string, app *packaged) (password string) {
	t.Helper()
	_, port, err := net.SplitHostPort(freeAddr(t))
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	password = hex.EncodeToString(random[:])
	enableWebSocket(t, root, n, password)
	body := fmt.Sprintf(`{"enabled":true,"address":"127.0.0.1:%d","password":"%s"}`, n, password)
	if err := app.call("PUT", "obs", body, nil); err != nil {
		t.Fatal("configure OBS WebSocket: ", strings.ReplaceAll(err.Error(), password, "***"))
	}
	t.Cleanup(func() {
		if err := app.call("PUT", "obs", `{"enabled":false,"forgetPassword":true}`, nil); err != nil {
			t.Error(err)
		}
	})
	return password
}

func (p *packaged) logs() string {
	p.t.Helper()
	var entries []json.RawMessage
	if err := p.call("GET", "logs", "", &entries); err != nil {
		p.t.Fatal(err)
	}
	data, err := json.Marshal(entries)
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

// TestPackagedBroadcast publishes with a portable OBS when LDC_OBS_DIR is set
// and with FFmpeg otherwise.
func TestPackagedBroadcast(t *testing.T) {
	exe := os.Getenv("LDC_PACKAGED_BIN")
	if exe == "" {
		t.Skip("set LDC_PACKAGED_BIN to the packaged executable")
	}
	requireFFmpeg(t)
	root := ""
	if os.Getenv("LDC_OBS_DIR") != "" {
		root = obsDir(t)
	}

	h := newHarness(t) // only observes the publisher
	observer := strings.TrimSuffix(strings.TrimPrefix(h.rtmpURL, "rtmp://"), "/live/obs")
	app := startPackaged(t, exe, root != "")
	rec := newRecorder(t, "127.0.0.1:0")
	platform, err := json.Marshal(map[string]any{"name": "recorder", "url": rec.url(), "streamKey": "test-key", "enabled": true})
	if err != nil {
		t.Fatal(err)
	}
	app.post("platforms", string(platform))
	server := "rtmp://" + mirror(t, app.ingest, observer) + "/live"

	if root != "" {
		v := videoFromEnv(t)
		configureOBS(t, root, server, testVideo(t, v), obsEncoders["x264"], v)
		t.Logf("OBS publishing %dx%d at %d kbps", v.width, v.height, v.kbps)
		obsPassword := connectWebSocket(t, root, app)
		startOBS(t, root)
		app.wait("OBS WebSocket connected and streaming", 45*time.Second, func(s control.Status) bool {
			return s.OBS.Connected && s.OBS.Streaming
		})
		if logs := app.logs(); strings.Contains(logs, obsPassword) || strings.Contains(logs, "test-key") {
			t.Error("a secret appears in the application's log")
		}
	} else {
		(&harness{t: t, rtmpURL: server + "/obs"}).publish()
		t.Log("FFmpeg publishing")
	}

	app.wait("receiving and sending", 45*time.Second, func(s control.Status) bool {
		return s.Ingest.Publishing && s.OutputsRunning && len(s.Platforms) == 1 && s.Platforms[0].State == "connected"
	})
	time.Sleep(10 * time.Second)
	h.expectDelay(rec, 0)

	window := func() {
		if os.Getenv("LDC_UI_NATIVE") == "" {
			return
		}
		for range 2 {
			var output bytes.Buffer
			cmd := exec.Command(exe, "ui", "-config", app.config)
			cmd.Stdout, cmd.Stderr = &output, &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			select {
			case err := <-exited:
				t.Errorf("the window ended by itself: %v: %s", err, output.String())
			case <-time.After(6 * time.Second):
				if err := cmd.Process.Kill(); err != nil {
					t.Error(err)
				}
				<-exited
			}
		}
		t.Log("window process opened and ended twice during the broadcast")
	}
	set := func(d time.Duration) {
		t.Helper()
		state := "delayed"
		if d == 0 {
			state = "live"
			app.post("delay/disable", `{"confirm":true}`)
		} else {
			app.post("delay/set", fmt.Sprintf(`{"seconds":%d}`, int(d.Seconds())))
		}
		app.wait(state+" "+d.String(), d+20*time.Second, func(s control.Status) bool {
			return s.Delay.State == state && s.Delay.RequestedSeconds == d.Seconds()
		})
		h.expectDelay(rec, d)
	}
	// first, while less has been buffered than protection asks for: the
	// transition screen fills in
	armed := time.Now()
	app.post("protection/enable", `{"seconds":40}`)
	app.wait("protected", 60*time.Second, func(s control.Status) bool { return s.Delay.Protection == "protected" })
	time.Sleep(3 * time.Second)
	returned := time.Now()
	set(0)

	set(30 * time.Second) // enable
	set(60 * time.Second) // increase
	window()
	h.expectDelay(rec, 60*time.Second)
	set(120 * time.Second) // increase
	set(30 * time.Second)  // reduce
	set(0)                 // disable
	time.Sleep(4 * time.Second)

	st := app.status()
	if p := st.Platforms[0]; p.State != "connected" || p.Connections != 1 || p.Dropped != 0 {
		t.Errorf("did not keep one clean session: %+v", p)
	}
	if sessions, closed, _ := rec.snapshot(); sessions != 1 || closed != 0 {
		t.Errorf("destination saw %d sessions, %d closed", sessions, closed)
	}
	// OBS's own stream must never be reported as going around the delay
	if len(st.OBS.OtherOutputs) != 0 {
		t.Errorf("OBS outputs reported as bypassing: %q", st.OBS.OtherOutputs)
	}
	m := st.Metrics
	t.Logf("application: %.1f%% of one processor, %d MB private, %d MB peak working set",
		m.CPUPercent, m.PrivateBytes>>20, m.PeakMemoryBytes>>20)
	if m.TimelineClamps != 0 || m.BufferResyncs != 0 {
		t.Errorf("engine had to repair the stream: clamps=%d resyncs=%d", m.TimelineClamps, m.BufferResyncs)
	}

	_, _, packets := rec.snapshot()
	game, screen := h.checkWindow(packets, armed, returned, 40*time.Second)
	t.Logf("protected window: %d gameplay and %d screen frames", game, screen)
	if screen == 0 || game == 0 {
		t.Error("expected both the transition screen and delayed gameplay")
	}
	video := 0
	for _, p := range packets {
		if p.kind == media.KindVideo {
			video++
		}
	}
	t.Logf("destination: %d video packets in one session", video)
	h.checkStream(packets)
	app.post("outputs/stop", `{"confirm":true}`)
	decodeCheck(t, rec.save(t))
}
