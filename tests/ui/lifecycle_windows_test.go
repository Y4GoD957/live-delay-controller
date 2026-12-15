package ui

// Exit from the tray in the states where something could keep the application
// from closing. Every case requires the application to end by itself and to
// record that it did, without ever reporting a stalled step.

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

type trayApp struct {
	*instance
	engine *process
	tray   windows.HWND
}

// startWithTray runs the application with its tray icon in dir.
func startWithTray(t *testing.T, bin, dir string, settings map[string]any, args ...string) *trayApp {
	t.Helper()
	a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: dir}
	cfg := map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api,
		"interface": map[string]any{"setupDone": true, "notifications": false}}
	for k, v := range settings {
		cfg[k] = v
	}
	path := writeConfig(t, dir, cfg)
	attachLog(t, dir)
	_ = os.Remove(filepath.Join(dir, "api-token"))
	app := &trayApp{instance: a, engine: startProcess(t, nil, bin, append([]string{"-config", path, "-no-window"}, args...)...)}
	a.waitReady()
	waitUntil(t, 10*time.Second, "the tray", func() bool {
		app.tray = topWindow("LiveDelayControllerTray", false, app.engine.cmd.Process.Pid)
		return app.tray != 0
	})
	return app
}

// addDestination adds a destination whose stored key is removed after the test.
func (a *trayApp) addDestination(url string) {
	a.t.Helper()
	a.addPlatform("Local test server", url)
	ids := a.platformIDs()
	a.t.Cleanup(func() { removeCredentials(a.t, ids) })
}

func (a *trayApp) chooseExit() {
	a.t.Helper()
	chooseFromTray(a.t, a.tray, a.engine.cmd.Process.Pid, vkUp, 1)
}

// answer replies to the confirmation shown while on air.
func (a *trayApp) answer(button uintptr) {
	a.t.Helper()
	var question windows.HWND
	waitUntil(a.t, 10*time.Second, "the confirmation", func() bool {
		question = windowOf(a.engine.cmd.Process.Pid, "#32770")
		return question != 0
	})
	postMessageW.Call(uintptr(question), wmCommand, button, 0)
}

// ended waits for the application to close and checks what it recorded.
func (a *trayApp) ended() {
	a.t.Helper()
	waitUntil(a.t, 20*time.Second, "the application to exit", func() bool { return !a.engine.running() })
	log, err := os.ReadFile(filepath.Join(a.dir, "logs", "ldc.log"))
	if err != nil {
		a.t.Fatal(err)
	}
	// this run only: the file is appended to
	last := string(log)
	if i := strings.LastIndex(last, "msg=starting"); i >= 0 {
		last = last[i:]
	}
	for _, want := range []string{`msg="exit requested" from="tray menu"`, "msg=stopped took="} {
		if !strings.Contains(last, want) {
			a.t.Errorf("the log lacks %q", want)
		}
	}
	if strings.Contains(last, "closing has stalled") {
		a.t.Errorf("closing stalled:\n%s", last)
	}
}

// silentServer accepts connections and never answers, like a destination or an
// OBS that hangs in the middle of a handshake.
func silentServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		close(done)
		l.Close()
	})
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				<-done
				conn.Close()
			}()
		}
	}()
	return l.Addr().String()
}

func TestExitFromEveryState(t *testing.T) {
	bin := nativeBinary(t)

	t.Run("repeated launches with hotkeys", func(t *testing.T) {
		dir := scratchDir(t)
		// unlikely to be taken by anything else on the computer
		keys := []map[string]any{{"keys": "Ctrl+Alt+Shift+F5", "action": "toggle"}}
		for range 8 {
			app := startWithTray(t, bin, dir, map[string]any{"hotkeys": keys})
			var problems []string
			if err := app.call("GET", "hotkeys/problems", nil, &problems); err != nil || len(problems) != 0 {
				t.Fatalf("the shortcut of the run before was not released: %v %v", problems, err)
			}
			app.chooseExit()
			app.ended()
		}
	})

	t.Run("destination hanging in the handshake", func(t *testing.T) {
		app := startWithTray(t, bin, scratchDir(t), nil, "-no-hotkeys")
		app.addDestination("rtmp://" + silentServer(t) + "/live")
		app.publish()
		waitUntil(t, 30*time.Second, "video", func() bool {
			s := app.status()
			return s.Ingest.Publishing && s.OutputsRunning
		})
		time.Sleep(2 * time.Second)
		app.chooseExit()
		app.answer(idYes)
		app.ended()
	})

	t.Run("transition screen on air, cancel then confirm", func(t *testing.T) {
		app := startWithTray(t, bin, scratchDir(t), nil, "-no-hotkeys")
		destination := startSink(t)
		app.addDestination("rtmp://" + destination.address + "/live")
		app.publish()
		waitUntil(t, 30*time.Second, "the broadcast", func() bool { return destination.count() > 0 })
		if err := app.call("POST", "protection/enable", map[string]any{"seconds": 120}, nil); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Second)

		app.chooseExit()
		app.answer(idNo)
		time.Sleep(2 * time.Second)
		if !app.engine.running() || !app.status().OutputsRunning || destination.count() != 1 {
			t.Fatal("cancelling the exit disturbed the broadcast")
		}
		app.chooseExit()
		app.answer(idYes)
		app.ended()
	})

	t.Run("OBS WebSocket not answering", func(t *testing.T) {
		app := startWithTray(t, bin, scratchDir(t), map[string]any{
			"obs": map[string]any{"enabled": true, "address": silentServer(t)}}, "-no-hotkeys")
		time.Sleep(2 * time.Second)
		app.chooseExit()
		app.ended()
	})
}

func removeCredentials(t *testing.T, ids []string) {
	t.Helper()
	store, err := secrets.System()
	if err != nil {
		t.Error(err)
		return
	}
	for _, id := range ids {
		if err := store.Delete(id); err != nil && !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("remove test credential: %v", err)
		}
	}
}
