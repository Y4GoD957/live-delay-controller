package desktop

import (
	"errors"
	"runtime"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

const (
	windowClassName = "webview" // set by the WebView2 binding
	swRestore       = 9
	iconResource    = 1 // set by the packaging script; absent in plain builds
)

// ErrNoWebView means the WebView2 runtime is not available.
var ErrNoWebView = errors.New("the WebView2 runtime is not available")

// RunWindow shows url in a native window and returns when it is closed.
func RunWindow(title, url, dataDir string) error {
	runtime.LockOSThread()
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  dataDir,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			IconId: iconResource,
			Title:  title, Width: 1180, Height: 780, Center: true,
		},
	})
	if w == nil {
		return ErrNoWebView
	}
	defer w.Destroy()
	w.Navigate(url)
	w.Run()
	return nil
}

func appWindow(title string) uintptr {
	h, _, _ := findWindow.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(windowClassName))),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(title))))
	return h
}

// FocusWindow brings an open application window to the front.
func FocusWindow(title string) bool {
	h := appWindow(title)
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
func CloseWindow(title string) {
	if h := appWindow(title); h != 0 {
		postMessage.Call(h, wmClose, 0, 0)
	}
}
