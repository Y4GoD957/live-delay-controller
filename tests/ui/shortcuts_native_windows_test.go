package ui

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Native shortcut validation against the packaged application. The key presses
// are synthesized with SendInput: Windows delivers them to RegisterHotKey like a
// keyboard's, but they are NOT a physical keyboard, which stays unverified. Runs
// only with LDC_UI_NATIVE, and only touches processes it started. The shortcuts
// use Ctrl+Alt+Shift+F13..F24 so they cannot collide with anything in use.

var sendInput = user32.NewProc("SendInput")
var getForegroundWindow = user32.NewProc("GetForegroundWindow")
var setForegroundWindow = user32.NewProc("SetForegroundWindow")

type keyInput struct {
	kind  uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

const (
	vkShift, vkControl, vkMenu = 0x10, 0x11, 0x12
	keyUp                      = 0x2
)

// press sends Ctrl+Alt+Shift+F<n> as a person would: modifiers down, key down
// and up, modifiers up.
func press(t *testing.T, n int) {
	t.Helper()
	key := uint16(0x70 + n - 1)
	sequence := []keyInput{
		{vk: vkControl}, {vk: vkMenu}, {vk: vkShift}, {vk: key},
		{vk: key, flags: keyUp}, {vk: vkShift, flags: keyUp}, {vk: vkMenu, flags: keyUp}, {vk: vkControl, flags: keyUp},
	}
	for i := range sequence {
		sequence[i].kind = 1 // INPUT_KEYBOARD
	}
	sent, _, err := sendInput.Call(uintptr(len(sequence)), uintptr(unsafe.Pointer(&sequence[0])), unsafe.Sizeof(sequence[0]))
	if int(sent) != len(sequence) {
		t.Fatalf("SendInput delivered %d of %d events: %v", sent, len(sequence), err)
	}
}

// shortcut numbers (F13...) of the actions under test
const (
	fSettings    = 13
	fDiagnostics = 14
	fCompact     = 15
	fOnTop       = 16
	fHide        = 17
	fToggle      = 18
	fShow        = 19
	fEnable      = 20
	fLive        = 21
	fProtect     = 22
	fProtectOff  = 23
)

type shortcutApp struct {
	*trayApp
	port string
	bin  string
}

func startShortcutApp(t *testing.T) *shortcutApp {
	t.Helper()
	bin := nativeBinary(t)
	port := freeAddress(t)
	_, port, _ = splitAddress(port)
	hot := func(n int, action string, extra map[string]any) map[string]any {
		h := map[string]any{"keys": fmt.Sprintf("Ctrl+Alt+Shift+F%d", n), "action": action}
		for k, v := range extra {
			h[k] = v
		}
		return h
	}
	dir := t.TempDir()
	a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: dir}
	cfg := map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api,
		"interface": map[string]any{"setupDone": true, "notifications": false, "minimizeToTray": false},
		"hotkeys": []map[string]any{
			hot(fSettings, "openSettings", nil), hot(fDiagnostics, "openDiagnostics", nil), hot(fCompact, "toggleCompact", nil),
			hot(fOnTop, "toggleOnTop", nil), hot(fHide, "hideWindow", nil), hot(fToggle, "toggleWindow", nil),
			hot(fShow, "openWindow", nil), hot(fEnable, "enable", map[string]any{"seconds": 45}),
			hot(fLive, "disable", nil), hot(fProtect, "protect", map[string]any{"seconds": 30}), hot(fProtectOff, "protectOff", nil),
		}}
	path := writeConfig(t, dir, cfg)
	attachLog(t, dir)
	_ = os.Remove(filepath.Join(dir, "api-token"))
	// the window processes the shortcuts start inherit this, so they can be inspected
	env := []string{"WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=" + port}
	app := &trayApp{instance: a, engine: startProcess(t, env, bin, "-config", path, "-no-window")}
	a.waitReady()
	waitUntil(t, 10*time.Second, "the tray", func() bool {
		app.tray = topWindow("LiveDelayControllerTray", false, app.engine.cmd.Process.Pid)
		return app.tray != 0
	})
	var problems []string
	if err := a.call("GET", "hotkeys/problems", nil, &problems); err != nil || len(problems) != 0 {
		t.Fatalf("the shortcuts did not register: %v %v", problems, err)
	}
	return &shortcutApp{trayApp: app, port: port, bin: bin}
}

func splitAddress(address string) (host, port string, err error) {
	for i := len(address) - 1; i >= 0; i-- {
		if address[i] == ':' {
			return address[:i], address[i+1:], nil
		}
	}
	return address, "", fmt.Errorf("no port in %q", address)
}

// window waits for the window process the engine started and returns it.
func (s *shortcutApp) window(t *testing.T) (windows.HWND, *browser) {
	t.Helper()
	var handle windows.HWND
	waitUntil(t, 20*time.Second, "the window", func() bool {
		for _, pid := range children(s.engine.cmd.Process.Pid) {
			if h := windowOf(pid, ""); h != 0 {
				handle = h
				return true
			}
		}
		return false
	})
	b := attach(t, s.port)
	b.until("the interface", "document.readyState === 'complete' && typeof currentPage === 'string' && currentPage !== ''")
	return handle, b
}

func (s *shortcutApp) windowGone(t *testing.T, what string) {
	t.Helper()
	waitUntil(t, 20*time.Second, what, func() bool {
		for _, pid := range children(s.engine.cmd.Process.Pid) {
			if windowOf(pid, "") != 0 {
				return false
			}
		}
		return true
	})
}

// processGone waits until the window process has exited and reports how long
// after its window disappeared that took.
func (s *shortcutApp) processGone(t *testing.T) {
	t.Helper()
	started := time.Now()
	waitUntil(t, 30*time.Second, "the window process to exit", func() bool { return len(children(s.engine.cmd.Process.Pid)) == 0 })
	t.Logf("the window process outlived its window by %v", time.Since(started).Round(time.Millisecond))
}

func TestNativeShortcuts(t *testing.T) {
	s := startShortcutApp(t)

	t.Run("show, navigate, compact, on top, hide, toggle", func(t *testing.T) {
		press(t, fShow)
		handle, b := s.window(t)
		full := windowWidth(handle)

		press(t, fSettings)
		b.until("settings", "currentPage === 'settings'")
		press(t, fDiagnostics)
		b.until("diagnostics", "currentPage === 'diagnostics'")

		// on top does not need compact mode, and survives closing and reopening
		press(t, fOnTop)
		waitUntil(t, 10*time.Second, "on top in the full window", func() bool { return isTopmost(handle) && windowWidth(handle) == full })
		press(t, fHide)
		s.windowGone(t, "the window to hide")
		s.processGone(t)
		press(t, fShow)
		handle, b = s.window(t)
		waitUntil(t, 10*time.Second, "on top again after reopening", func() bool { return isTopmost(handle) })
		press(t, fOnTop)
		waitUntil(t, 10*time.Second, "not on top", func() bool { return !isTopmost(handle) })

		press(t, fCompact)
		waitUntil(t, 10*time.Second, "the compact window", func() bool { return windowWidth(handle) < full*2/3 })
		press(t, fOnTop)
		waitUntil(t, 10*time.Second, "always on top", func() bool { return isTopmost(handle) })
		press(t, fOnTop)
		waitUntil(t, 10*time.Second, "not on top", func() bool { return !isTopmost(handle) })
		press(t, fCompact)
		waitUntil(t, 10*time.Second, "the full window", func() bool { return windowWidth(handle) == full })

		// repeated presses of the same shortcut end in a defined state
		for range 4 {
			press(t, fOnTop)
		}
		b.until("the commands to finish", "true")

		press(t, fHide)
		s.windowGone(t, "the window to hide")
		if err := s.call("GET", "health", nil, nil); err != nil {
			t.Fatalf("hiding the window stopped the engine: %v", err)
		}
		press(t, fToggle)
		s.window(t)
		press(t, fToggle)
		s.windowGone(t, "the window to toggle off")
		s.processGone(t)
	})

	t.Run("show right after hide", func(t *testing.T) {
		// a window that is closing is gone for the user: asking for it again must open one
		press(t, fShow)
		s.window(t)
		press(t, fHide)
		s.windowGone(t, "the window to hide")
		press(t, fShow)
		s.window(t)
		press(t, fHide)
		s.windowGone(t, "the window to hide")
		s.processGone(t)
	})

	t.Run("minimized window", func(t *testing.T) {
		press(t, fShow)
		handle, b := s.window(t)
		showWindowProc.Call(uintptr(handle), swMinimize)
		press(t, fSettings)
		b.until("settings while minimized", "currentPage === 'settings'")
		press(t, fHide)
		s.windowGone(t, "the window to hide")
	})

	t.Run("window process crash with a command pending", func(t *testing.T) {
		press(t, fShow)
		_, b := s.window(t)
		b.until("the overview", "currentPage === 'overview'")
		before := s.delay()
		kill := func() {
			for _, pid := range children(s.engine.cmd.Process.Pid) {
				_ = exec.Command("taskkill", "/F", "/PID", strconv.Itoa(pid)).Run() // a window process this test started
			}
		}
		// the command may or may not have reached the window before it died; either way
		// the answer must not claim it ran, and it must never run in the next window
		code := make(chan int, 1)
		go func() {
			req, _ := http.NewRequest("POST", "http://"+s.api+"/api/window/command", strings.NewReader(`{"action":"navigate","page":"logs"}`))
			req.Header.Set("Authorization", "Bearer "+s.token)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				code <- 0
				return
			}
			res.Body.Close()
			code <- res.StatusCode
		}()
		kill()
		got := <-code
		t.Logf("answer for a command to a dying window: %d", got)
		if got == http.StatusOK {
			t.Log("the command was acknowledged before the process died")
		} else if got != http.StatusConflict && got != http.StatusGatewayTimeout {
			t.Errorf("the answer for a command to a dead window was %d, want 409 (not run) or 504 (uncertain)", got)
		}
		s.processGone(t)
		if err := s.call("GET", "health", nil, nil); err != nil || s.delay() != before {
			t.Fatalf("a window crash disturbed the engine: %v %+v -> %+v", err, before, s.delay())
		}
		// a new window starts at the overview, not at a page a dead window was asked for
		press(t, fShow)
		_, b = s.window(t)
		b.until("the overview", "currentPage === 'overview'")
		if got != http.StatusOK && b.is("currentPage === 'logs'") {
			t.Error("a command meant for the dead window ran in the new one")
		}
		press(t, fSettings)
		b.until("settings in the new window", "currentPage === 'settings'")
		press(t, fHide)
		s.windowGone(t, "the window to hide")
		s.processGone(t)
	})

	t.Run("tray only: delay and protection authorization", func(t *testing.T) {
		s.windowGone(t, "no window")
		press(t, fEnable)
		waitUntil(t, 10*time.Second, "the delay", func() bool { return s.delay().RequestedSeconds == 45 })
		press(t, fProtect) // legacy shortcut, unconfirmed: arms only
		waitUntil(t, 10*time.Second, "protection", func() bool { return s.delay().Protection != "disabled" })
		held := s.delay().RequestedSeconds

		// neither going live nor removing protection works without the confirmation
		press(t, fLive)
		press(t, fProtectOff)
		press(t, fProtect)                  // would have been the old toggle
		time.Sleep(1500 * time.Millisecond) // nothing to wait for: the absence of a change is the result
		if d := s.delay(); d.Protection == "disabled" || d.RequestedSeconds < held {
			t.Fatalf("an unconfirmed shortcut weakened protection: %+v", d)
		}
		// an ordinary change still works while protection is not involved
		for range 10 {
			press(t, fEnable)
		}
		if d := s.delay(); d.Protection == "disabled" {
			t.Fatalf("repeated presses dropped protection: %+v", d)
		}
	})

	t.Run("the user's confirmation is what allows it", func(t *testing.T) {
		var cfg struct{ Hotkeys []map[string]any }
		if err := s.call("GET", "settings", nil, &cfg); err != nil {
			t.Fatal(err)
		}
		for _, h := range cfg.Hotkeys {
			if h["action"] == "disable" {
				h["confirmed"] = true
			}
		}
		if err := s.call("PUT", "settings", map[string]any{"hotkeys": cfg.Hotkeys}, nil); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, 10*time.Second, "the shortcuts to register again", func() bool {
			var problems []string
			return s.call("GET", "hotkeys/problems", nil, &problems) == nil && len(problems) == 0
		})
		press(t, fLive)
		waitUntil(t, 10*time.Second, "return to live", func() bool { return s.delay().RequestedSeconds == 0 })
	})

	t.Run("shutdown with a command waiting for a window", func(t *testing.T) {
		s.windowGone(t, "no window")
		result := make(chan int, 1)
		go func() {
			code := 0
			req, _ := http.NewRequest("POST", "http://"+s.api+"/api/window/command", strings.NewReader(`{"action":"navigate","page":"logs"}`))
			req.Header.Set("Authorization", "Bearer "+s.token)
			if res, err := http.DefaultClient.Do(req); err == nil {
				code = res.StatusCode
				res.Body.Close()
			}
			result <- code
		}()
		time.Sleep(300 * time.Millisecond) // the command is waiting for a window that does not exist
		started := time.Now()
		if err := s.call("POST", "app/quit", nil, nil); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, 20*time.Second, "the application to exit", func() bool { return !s.engine.running() })
		t.Logf("exit took %v with a command pending", time.Since(started).Round(time.Millisecond))
		select {
		case code := <-result:
			if code == http.StatusOK {
				t.Errorf("the pending command was reported as done")
			}
			t.Logf("the pending command answered %d", code)
		case <-time.After(10 * time.Second):
			t.Error("the pending command never answered")
		}
	})
}

// With another application in the foreground, the global shortcut still reaches
// the engine and does not take the focus. Uses the disposable portable OBS of
// LDC_OBS_PORTABLE; skipped when it is not provided.
func TestNativeShortcutWhileOBSHasFocus(t *testing.T) {
	root := os.Getenv("LDC_OBS_PORTABLE")
	if os.Getenv("LDC_UI_NATIVE") == "" || root == "" {
		t.Skip("LDC_UI_NATIVE and LDC_OBS_PORTABLE are required")
	}
	s := startShortcutApp(t)
	obs := exec.Command(filepath.Join(root, "bin", "64bit", "obs64.exe"), "--portable", "--multi", "--disable-updater", "--disable-shutdown-check")
	obs.Dir = filepath.Join(root, "bin", "64bit")
	if err := obs.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // only the process this test started, with its own children
		_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(obs.Process.Pid)).Run()
		_ = obs.Wait()
	})
	var handle windows.HWND
	waitUntil(t, 60*time.Second, "the OBS window", func() bool {
		callback := windows.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
			var owner uint32
			_, _ = windows.GetWindowThreadProcessId(h, &owner)
			if int(owner) == obs.Process.Pid && windows.IsWindowVisible(h) {
				var title [256]uint16
				user32.NewProc("GetWindowTextW").Call(uintptr(h), uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
				if windows.UTF16ToString(title[:]) != "" {
					handle = h
					return 0
				}
			}
			return 1
		})
		_ = windows.EnumWindows(callback, nil)
		return handle != 0
	})
	setForegroundWindow.Call(uintptr(handle))
	var foreground uintptr
	waitUntil(t, 10*time.Second, "OBS in the foreground", func() bool {
		foreground, _, _ = getForegroundWindow.Call()
		return windows.HWND(foreground) == handle
	})
	press(t, fEnable)
	waitUntil(t, 10*time.Second, "the delay while OBS has focus", func() bool { return s.delay().RequestedSeconds == 45 })
	// OBS may open its own dialogs, so the check is that the focus did not move to
	// the controller or to a window it started
	now, _, _ := getForegroundWindow.Call()
	var owner uint32
	_, _ = windows.GetWindowThreadProcessId(windows.HWND(now), &owner)
	var title [128]uint16
	user32.NewProc("GetWindowTextW").Call(now, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	t.Logf("foreground after the shortcut: pid %d, title %q (OBS pid %d, controller pid %d)",
		owner, windows.UTF16ToString(title[:]), obs.Process.Pid, s.engine.cmd.Process.Pid)
	if int(owner) == s.engine.cmd.Process.Pid || slices.Contains(children(s.engine.cmd.Process.Pid), int(owner)) {
		t.Error("a delay shortcut moved the focus to the controller")
	}
}
