package hotkeys

import (
	"context"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	wmQuit      = 0x0012
	wmHotkey    = 0x0312
	wmUser      = 0x0400
	modNoRepeat = 0x4000
)

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	registerHotKey     = user32.NewProc("RegisterHotKey")
	unregisterHotKey   = user32.NewProc("UnregisterHotKey")
	getMessage         = user32.NewProc("GetMessageW")
	peekMessage        = user32.NewProc("PeekMessageW")
	postThreadMessage  = user32.NewProc("PostThreadMessageW")
	getCurrentThreadID = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

// msg mirrors the Windows MSG structure.
type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

// Binding is a combination and what it does.
type Binding struct {
	Combo  Combo
	Label  string
	Action func()
}

// Listener holds the registered shortcuts.
type Listener struct {
	thread uint32
	done   chan struct{}
}

// Listen registers the bindings and dispatches key presses until ctx is
// cancelled. Combinations already taken by another program are reported in
// conflicts and skipped.
func Listen(ctx context.Context, bindings []Binding) (l *Listener, conflicts []error) {
	l = &Listener{done: make(chan struct{})}
	ready := make(chan []error)

	go func() {
		defer close(l.done)
		// hotkeys are delivered to the message queue of the registering thread
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		var m msg
		peekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, wmUser, wmUser, 0) // create the queue
		id, _, _ := getCurrentThreadID.Call()
		l.thread = uint32(id)

		var failed []error
		for i, b := range bindings {
			ok, _, err := registerHotKey.Call(0, uintptr(i+1), uintptr(b.Combo.Modifiers|modNoRepeat), uintptr(b.Combo.Key))
			if ok == 0 {
				failed = append(failed, fmt.Errorf("hotkey %s is unavailable (in use by another program?): %w", b.Label, err))
				continue
			}
			defer unregisterHotKey.Call(0, uintptr(i+1))
		}
		ready <- failed

		for {
			r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 { // WM_QUIT or error
				return
			}
			if m.message == wmHotkey && m.wParam >= 1 && int(m.wParam) <= len(bindings) {
				bindings[m.wParam-1].Action()
			}
		}
	}()

	conflicts = <-ready
	context.AfterFunc(ctx, func() { postThreadMessage.Call(uintptr(l.thread), wmQuit, 0, 0) })
	return l, conflicts
}

// Wait blocks until the shortcuts have been released after cancellation.
func (l *Listener) Wait() {
	<-l.done
}
