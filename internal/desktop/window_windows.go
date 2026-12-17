package desktop

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

const (
	windowClassName = "webview" // set by the WebView2 binding
	swRestore       = 9
	iconResource    = 1 // set by the packaging script; absent in plain builds

	swpNoActivate       = 0x0010
	swpNoMove           = 0x0002
	swpNoSize           = 0x0001
	swpNoZOrder         = 0x0004
	monitorNearest      = 2
	dwmUseImmersiveDark = 20
)

// default and smallest sizes at 100% display scale
var (
	normalSize  = Rect{Width: 1180, Height: 820}
	compactSize = Rect{Width: 400, Height: 600}
	minimumSize = Rect{Width: 340, Height: 440}
)

var (
	setProp               = user32.NewProc("SetPropW")
	getProp               = user32.NewProc("GetPropW")
	findWindowEx          = user32.NewProc("FindWindowExW")
	getWindowThreadPID    = user32.NewProc("GetWindowThreadProcessId")
	setWindowPos          = user32.NewProc("SetWindowPos")
	getWindowRect         = user32.NewProc("GetWindowRect")
	isZoomed              = user32.NewProc("IsZoomed")
	getDpiForWindow       = user32.NewProc("GetDpiForWindow")
	monitorFromWindow     = user32.NewProc("MonitorFromWindow")
	getMonitorInfo        = user32.NewProc("GetMonitorInfoW")
	dwmSetWindowAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
)

// ErrNoWebView means the WebView2 runtime is not available.
var ErrNoWebView = errors.New("the WebView2 runtime is not available")

type winRect struct{ left, top, right, bottom int32 }

type monitorInfo struct {
	size    uint32
	monitor winRect
	work    winRect
	flags   uint32
}

// appFrame manages size, position and compact mode of the open window.
type appFrame struct {
	handle uintptr

	mu    sync.Mutex
	state WindowState
}

func (f *appFrame) scale(r Rect) Rect {
	dpi, _, _ := getDpiForWindow.Call(f.handle)
	if dpi == 0 {
		dpi = 96
	}
	r.Width, r.Height = r.Width*int32(dpi)/96, r.Height*int32(dpi)/96
	return r
}

func (f *appFrame) workArea() Rect {
	monitor, _, _ := monitorFromWindow.Call(f.handle, monitorNearest)
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return Rect{Width: 1920, Height: 1080}
	}
	w := info.work
	return Rect{X: w.left, Y: w.top, Width: w.right - w.left, Height: w.bottom - w.top}
}

func (f *appFrame) current() (Rect, bool) {
	var r winRect
	minimized, _, _ := isIconic.Call(f.handle)
	maximized, _, _ := isZoomed.Call(f.handle)
	ok, _, _ := getWindowRect.Call(f.handle, uintptr(unsafe.Pointer(&r)))
	return Rect{X: r.left, Y: r.top, Width: r.right - r.left, Height: r.bottom - r.top},
		ok != 0 && minimized == 0 && maximized == 0
}

// remember records where the window is, under the current mode.
func (f *appFrame) remember() {
	r, ok := f.current()
	if !ok {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state.Compact {
		f.state.Small = r
	} else {
		f.state.Normal = r
	}
}

// place puts the window where the mode was last, or at its default size
// centered on the screen.
func (f *appFrame) place() {
	f.mu.Lock()
	saved, fallback := f.state.Normal, normalSize
	if f.state.Compact {
		saved, fallback = f.state.Small, compactSize
	}
	onTop := f.state.OnTop
	f.mu.Unlock()

	if maximized, _, _ := isZoomed.Call(f.handle); maximized != 0 {
		showWindow.Call(f.handle, swRestore)
	}
	area := f.workArea()
	if saved.empty() {
		saved = f.scale(fallback)
		saved.X = area.X + (area.Width-saved.Width)/2
		saved.Y = area.Y + (area.Height-saved.Height)/2
	}
	r := saved.fit(area)
	order := ^uintptr(1) // HWND_NOTOPMOST (-2)
	if onTop {
		order = ^uintptr(0) // HWND_TOPMOST (-1)
	}
	setWindowPos.Call(f.handle, order, uintptr(r.X), uintptr(r.Y), uintptr(r.Width), uintptr(r.Height), swpNoActivate)
}

// apply switches between the full and the compact window. The interface calls
// it on every change of mode, pin or theme.
func (f *appFrame) apply(compact, onTop, dark bool) {
	var darkTitle int32
	if dark {
		darkTitle = 1
	}
	// older Windows versions ignore the attribute
	dwmSetWindowAttribute.Call(f.handle, dwmUseImmersiveDark, uintptr(unsafe.Pointer(&darkTitle)), unsafe.Sizeof(darkTitle))

	f.mu.Lock()
	changed := f.state.Compact != compact
	f.mu.Unlock()
	if changed {
		f.remember()
	}
	f.mu.Lock()
	f.state.Compact, f.state.OnTop = compact, onTop
	f.mu.Unlock()
	if changed {
		f.place()
		return
	}
	order := ^uintptr(1)
	if onTop {
		order = ^uintptr(0)
	}
	setWindowPos.Call(f.handle, order, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

func (f *appFrame) snapshot() WindowState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

// Run shows the window and returns when it is closed.
func (o Window) Run() error {
	runtime.LockOSThread()
	// The WebView2 runtime can take seconds to start, with the window already on
	// screen. Marking it only afterwards would let an exit in that time miss it.
	marked := make(chan struct{})
	defer close(marked)
	go markWhenCreated(o.Title, o.Key, marked)
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  o.DataDir,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			IconId: iconResource,
			Title:  o.Title, Width: uint(normalSize.Width), Height: uint(normalSize.Height), Center: true,
		},
	})
	if w == nil {
		return ErrNoWebView
	}
	defer w.Destroy()

	frame := &appFrame{handle: uintptr(w.Window()), state: LoadWindowState(o.StateFile)}
	setProp.Call(frame.handle, uintptr(unsafe.Pointer(propName(o.Key))), 1)
	if o.Bare {
		frame.state.Compact, frame.state.OnTop = true, false
	}
	smallest := frame.scale(minimumSize)
	w.SetSize(int(smallest.Width), int(smallest.Height), webview2.HintMin)
	frame.place()

	var toTray atomic.Bool
	if !o.Bare {
		if err := o.bind(w, frame, &toTray); err != nil {
			return err
		}
	}

	done := make(chan struct{})
	var watching sync.WaitGroup
	watching.Add(1)
	go func() {
		defer watching.Done()
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				frame.remember()
				minimized, _, _ := isIconic.Call(frame.handle)
				if minimized != 0 && o.MinimizeToTray != nil && o.MinimizeToTray() && toTray.CompareAndSwap(false, true) {
					postMessage.Call(frame.handle, wmClose, 0, 0)
				}
			}
		}
	}()

	w.Navigate(o.URL)
	w.Run()
	close(done)
	watching.Wait()
	// losing the placement is harmless
	_ = frame.snapshot().save(o.StateFile)
	if !toTray.Load() && o.Closed != nil {
		o.Closed()
	}
	return nil
}

// bind gives the page the few things it can ask of its own window.
func (o Window) bind(w webview2.WebView, frame *appFrame, toTray *atomic.Bool) error {
	if err := w.Bind("ldcPickFile", func(kind string) {
		go func() {
			path, err := json.Marshal(pickFile(frame.handle, kind))
			if err != nil {
				return
			}
			w.Dispatch(func() { w.Eval("window.ldcFilePicked(" + string(path) + ")") })
		}()
	}); err != nil {
		return err
	}
	if err := w.Bind("ldcWindow", frame.apply); err != nil {
		return err
	}
	if err := w.Bind("ldcWindowState", frame.snapshot); err != nil {
		return err
	}
	// hiding leaves the application running, whatever closing the window does
	if err := w.Bind("ldcHide", func() {
		toTray.Store(true)
		postMessage.Call(frame.handle, wmClose, 0, 0)
	}); err != nil {
		return err
	}
	if o.OpenChat != nil {
		if err := w.Bind("ldcChat", o.OpenChat); err != nil {
			return err
		}
	}
	return nil
}

// markWhenCreated marks this process's window as soon as it exists.
func markWhenCreated(title, key string, done <-chan struct{}) {
	class, name, mark := windows.StringToUTF16Ptr(windowClassName), windows.StringToUTF16Ptr(title), propName(key)
	self := uint32(windows.GetCurrentProcessId())
	for {
		var h uintptr
		for {
			h, _, _ = findWindowEx.Call(0, h, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(name)))
			if h == 0 {
				break
			}
			var pid uint32
			getWindowThreadPID.Call(h, uintptr(unsafe.Pointer(&pid)))
			if pid == self {
				setProp.Call(h, uintptr(unsafe.Pointer(mark)), 1)
				return
			}
		}
		select {
		case <-done:
			return
		case <-time.After(2 * time.Millisecond):
		}
	}
}

// propName marks a window with the settings it belongs to.
func propName(key string) *uint16 {
	sum := sha256.Sum256([]byte(strings.ToLower(key)))
	return windows.StringToUTF16Ptr(fmt.Sprintf("LiveDelayController-%x", sum[:8]))
}

func appWindow(title, key string) uintptr {
	class, name, mark := windows.StringToUTF16Ptr(windowClassName), windows.StringToUTF16Ptr(title), propName(key)
	var h uintptr
	for {
		h, _, _ = findWindowEx.Call(0, h, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(name)))
		if h == 0 {
			return 0
		}
		// A window that was closed disappears about 170 ms before its process
		// ends (measured). Counting it as open would swallow a "show" sent in
		// that gap. The window is never kept hidden on purpose, so hidden means
		// closing.
		if mine, _, _ := getProp.Call(h, uintptr(unsafe.Pointer(mark))); mine != 0 && windows.IsWindowVisible(windows.HWND(h)) {
			return h
		}
	}
}

// WindowOpen reports whether this application window exists.
func WindowOpen(title, key string) bool { return appWindow(title, key) != 0 }

// FocusWindow brings an open application window to the front.
func FocusWindow(title, key string) bool {
	h := appWindow(title, key)
	if h == 0 {
		return false
	}
	if minimized, _, _ := isIconic.Call(h); minimized != 0 {
		showWindow.Call(h, swRestore)
	}
	setForegroundWindow.Call(h)
	return true
}

// CloseWindow asks an open application window to close.
func CloseWindow(title, key string) {
	if h := appWindow(title, key); h != 0 {
		postMessage.Call(h, wmClose, 0, 0)
	}
}
