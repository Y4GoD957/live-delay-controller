package ui

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// These tests open the real WebView2 window, so they put windows and a tray icon
// on the screen. They only run when LDC_UI_NATIVE is set, and only ever touch
// windows of the processes they started.

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	postMessageW   = user32.NewProc("PostMessageW")
	showWindowProc = user32.NewProc("ShowWindow")
	getWindowRect  = user32.NewProc("GetWindowRect")
	getWindowLongW = user32.NewProc("GetWindowLongPtrW")
)

const (
	wmClose     = 0x0010
	wmCommand   = 0x0111
	idNo        = 7
	swMinimize  = 6
	wsExTopmost = 0x8
	appTitle    = "Live Delay Controller"
)

// windowOf returns a visible top level window of a process, by class when given.
func windowOf(pid int, class string) windows.HWND {
	var found windows.HWND
	callback := windows.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		var owner uint32
		if _, err := windows.GetWindowThreadProcessId(h, &owner); err != nil || int(owner) != pid {
			return 1
		}
		name := make([]uint16, 64)
		if _, err := windows.GetClassName(h, &name[0], int32(len(name))); err != nil {
			return 1
		}
		var title [128]uint16
		user32.NewProc("GetWindowTextW").Call(uintptr(h), uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
		if windows.IsWindowVisible(h) && windows.UTF16ToString(title[:]) == appTitle &&
			(class == "" || windows.UTF16ToString(name) == class) {
			found = h
			return 0
		}
		return 1
	})
	_ = windows.EnumWindows(callback, nil) // stopping early reports an error
	return found
}

func windowWidth(h windows.HWND) int {
	var r struct{ Left, Top, Right, Bottom int32 }
	getWindowRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	return int(r.Right - r.Left)
}

func isTopmost(h windows.HWND) bool {
	index := int32(-20) // GWL_EXSTYLE
	style, _, _ := getWindowLongW.Call(uintptr(h), uintptr(index))
	return style&wsExTopmost != 0
}

type process struct {
	cmd    *exec.Cmd
	exited chan struct{}
}

func startProcess(t *testing.T, env []string, bin string, args ...string) *process {
	t.Helper()
	p := &process{cmd: exec.Command(bin, args...), exited: make(chan struct{})}
	p.cmd.Env = append(os.Environ(), env...)
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = p.cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.exited
	})
	return p
}

// attachLog prints the application's log, and the stacks it wrote if closing
// stalled, when the test fails: what a report of "it did not exit" needs.
func attachLog(t *testing.T, dir string) {
	t.Helper()
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		for _, name := range []string{"ldc.log", "shutdown-stacks.txt"} {
			if data, err := os.ReadFile(filepath.Join(dir, "logs", name)); err == nil {
				t.Logf("%s:\n%s", name, data)
			}
		}
	})
}

func (p *process) running() bool {
	select {
	case <-p.exited:
		return false
	default:
		return true
	}
}

// openWindowWithPort also returns the DevTools port, to reach further windows.
func (a *instance) openWindowWithPort(bin string) (*process, *browser, string) {
	a.t.Helper()
	p, b, _, port := a.open(bin)
	return p, b, port
}

// openWindow starts the window process of an instance with DevTools open.
func (a *instance) openWindow(bin string) (*process, *browser, windows.HWND) {
	a.t.Helper()
	p, b, handle, _ := a.open(bin)
	return p, b, handle
}

func (a *instance) open(bin string) (*process, *browser, windows.HWND, string) {
	a.t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		a.t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	// the browser processes of the window release their files a moment after it
	// ends; this runs after the process is stopped and before the folder goes
	a.t.Cleanup(func() {
		for range 50 {
			if os.RemoveAll(filepath.Join(a.dir, "webview2")) == nil {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
	})
	p := startProcess(a.t, []string{"WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=" + port},
		bin, "ui", "-config", filepath.Join(a.dir, "config.json"))
	b := attach(a.t, port)
	// the navigation exists in every version; the title once it has started
	b.until("the interface in the window", "document.querySelector('nav') && document.readyState === 'complete' && (document.querySelector('#page-title')?.textContent ?? true)")
	var handle windows.HWND
	waitUntil(a.t, 10*time.Second, "the native window", func() bool {
		handle = windowOf(p.cmd.Process.Pid, "")
		return handle != 0
	})
	return p, b, handle, port
}

func (a *instance) setInterface(change map[string]any) {
	a.t.Helper()
	var s struct{ Interface map[string]any }
	if err := a.call("GET", "settings", nil, &s); err != nil {
		a.t.Fatal(err)
	}
	for k, v := range change {
		s.Interface[k] = v
	}
	if err := a.call("PUT", "settings", map[string]any{"interface": s.Interface}, nil); err != nil {
		a.t.Fatal(err)
	}
}

func nativeBinary(t *testing.T) string {
	t.Helper()
	if os.Getenv("LDC_UI_NATIVE") == "" {
		t.Skip("LDC_UI_NATIVE is not set")
	}
	bin := executable(t)
	t.Setenv("LDC_UI_BIN", bin)
	return bin
}

func TestNativeWindow(t *testing.T) {
	bin := nativeBinary(t)
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})

	p, b, handle := app.openWindow(bin)
	b.until("the native functions", "typeof window.ldcWindow === 'function' && typeof window.ldcPickFile === 'function'")
	full := windowWidth(handle)

	b.click("#compact")
	waitUntil(t, 10*time.Second, "a smaller window", func() bool { return windowWidth(handle) < full*2/3 })
	small := windowWidth(handle)
	b.click("#c-pin")
	waitUntil(t, 10*time.Second, "always on top", func() bool { return isTopmost(handle) })

	// closing keeps the engine and remembers the compact window
	postMessageW.Call(uintptr(handle), wmClose, 0, 0)
	waitUntil(t, 15*time.Second, "the window process to end", func() bool { return !p.running() })
	if err := app.call("GET", "health", nil, nil); err != nil {
		t.Fatalf("closing the window stopped the engine: %v", err)
	}
	p, b, handle = app.openWindow(bin)
	waitUntil(t, 10*time.Second, "compact again, on top", func() bool {
		return windowWidth(handle) == small && isTopmost(handle) && b.is("document.body.classList.contains('compact')")
	})
	b.click("#c-expand")
	// always on top is independent of the mode: leaving compact keeps it
	waitUntil(t, 10*time.Second, "the full window, still on top", func() bool { return windowWidth(handle) == full && isTopmost(handle) })

	// minimizing to the tray closes the window and nothing else, even when
	// closing the window is set to quit
	app.setInterface(map[string]any{"minimizeToTray": true, "closeToTray": false})
	showWindowProc.Call(uintptr(handle), swMinimize)
	waitUntil(t, 15*time.Second, "the minimized window to end", func() bool { return !p.running() })
	time.Sleep(2 * time.Second)
	if err := app.call("GET", "health", nil, nil); err != nil {
		t.Fatalf("minimizing stopped the engine: %v", err)
	}
}

// With "close to tray" off, closing the window quits, but never cuts a broadcast
// without an answer.
func TestClosingTheWindowCanQuit(t *testing.T) {
	bin := nativeBinary(t)
	for _, broadcasting := range []bool{false, true} {
		t.Run(map[bool]string{false: "idle", true: "on air"}[broadcasting], func(t *testing.T) {
			// the engine needs its tray here, which also owns the confirmation
			dir := t.TempDir()
			a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: dir}
			writeConfig(t, dir, map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api,
				"interface": map[string]any{"setupDone": true, "closeToTray": false, "notifications": false}})
			engine := startProcess(t, nil, bin, "-config", filepath.Join(dir, "config.json"), "-no-window", "-no-hotkeys")
			a.waitReady()

			if broadcasting {
				destination := startSink(t)
				a.addPlatform("Local test server", "rtmp://"+destination.address+"/live")
				t.Cleanup(func() {
					for _, id := range a.platformIDs() {
						_ = a.call("DELETE", "platforms/"+id, nil, nil)
					}
				})
				a.publish()
				waitUntil(t, 30*time.Second, "the broadcast", func() bool { return destination.count() > 0 })
			}

			p, _, handle := a.openWindow(bin)
			postMessageW.Call(uintptr(handle), wmClose, 0, 0)
			waitUntil(t, 15*time.Second, "the window to close", func() bool { return !p.running() })

			if !broadcasting {
				waitUntil(t, 15*time.Second, "the application to quit", func() bool { return !engine.running() })
				return
			}
			var question windows.HWND
			waitUntil(t, 15*time.Second, "the confirmation", func() bool {
				question = windowOf(engine.cmd.Process.Pid, "#32770")
				return question != 0
			})
			postMessageW.Call(uintptr(question), wmCommand, idNo, 0)
			time.Sleep(3 * time.Second)
			if !engine.running() || !a.status().OutputsRunning {
				t.Fatal("answering no still ended the broadcast")
			}
		})
	}
}
