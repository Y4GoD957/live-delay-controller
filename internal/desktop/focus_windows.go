package desktop

import (
	"syscall"
	"unsafe"
)

var (
	getForegroundWindow        = syscall.NewLazyDLL("user32.dll").NewProc("GetForegroundWindow")
	getWindowText              = syscall.NewLazyDLL("user32.dll").NewProc("GetWindowTextW")
	queryUserNotificationState = syscall.NewLazyDLL("shell32.dll").NewProc("SHQueryUserNotificationState")
)

// Focus describes what is in front: the title of the focused window and whether
// Windows reports a full-screen program. No other process is opened or touched.
func Focus() (title, screen string) {
	if window, _, _ := getForegroundWindow.Call(); window != 0 {
		var buf [256]uint16
		n, _, _ := getWindowText.Call(window, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		title = syscall.UTF16ToString(buf[:min(int(n), len(buf))])
	}
	var state int32
	if r, _, _ := queryUserNotificationState.Call(uintptr(unsafe.Pointer(&state))); r == 0 {
		switch state {
		case 2:
			screen = "full-screen"
		case 3:
			screen = "exclusive full-screen"
		case 4:
			screen = "presentation"
		default:
			screen = "windowed"
		}
	}
	return title, screen
}
