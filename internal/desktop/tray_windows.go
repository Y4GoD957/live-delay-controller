package desktop

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmDestroy      = 0x0002
	wmClose        = 0x0010
	wmNull         = 0x0000
	wmTimer        = 0x0113
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205
	wmTrayCallback = 0x8000 + 1

	nimAdd    = 0
	nimModify = 1
	nimDelete = 2

	nifMessage = 0x01
	nifIcon    = 0x02
	nifTip     = 0x04
	nifInfo    = 0x10

	niifWarning = 0x2

	mfString    = 0x0
	mfGrayed    = 0x1
	mfChecked   = 0x8
	mfPopup     = 0x10
	mfSeparator = 0x800

	tpmReturnCmd   = 0x100
	tpmRightButton = 0x2

	iconSize    = 32
	iconVersion = 0x00030000
)

var (
	shell32         = windows.NewLazySystemDLL("shell32.dll")
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	notifyIcon      = shell32.NewProc("Shell_NotifyIconW")
	getModuleHandle = kernel32.NewProc("GetModuleHandleW")

	registerClassEx       = user32.NewProc("RegisterClassExW")
	createWindowEx        = user32.NewProc("CreateWindowExW")
	defWindowProc         = user32.NewProc("DefWindowProcW")
	destroyWindow         = user32.NewProc("DestroyWindow")
	postQuitMessage       = user32.NewProc("PostQuitMessage")
	postMessage           = user32.NewProc("PostMessageW")
	getMessage            = user32.NewProc("GetMessageW")
	translateMessage      = user32.NewProc("TranslateMessage")
	dispatchMessage       = user32.NewProc("DispatchMessageW")
	setTimer              = user32.NewProc("SetTimer")
	registerWindowMessage = user32.NewProc("RegisterWindowMessageW")
	createPopupMenu       = user32.NewProc("CreatePopupMenu")
	appendMenu            = user32.NewProc("AppendMenuW")
	destroyMenu           = user32.NewProc("DestroyMenu")
	trackPopupMenu        = user32.NewProc("TrackPopupMenu")
	setMenuDefaultItem    = user32.NewProc("SetMenuDefaultItem")
	setForegroundWindow   = user32.NewProc("SetForegroundWindow")
	getCursorPos          = user32.NewProc("GetCursorPos")
	createIconFromRes     = user32.NewProc("CreateIconFromResourceEx")
	findWindow            = user32.NewProc("FindWindowW")
	showWindow            = user32.NewProc("ShowWindow")
	isIconic              = user32.NewProc("IsIconic")
)

type notifyIconData struct {
	Size            uint32
	Window          uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUID            windows.GUID
	BalloonIcon     uintptr
}

type windowClass struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type message struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

// Tray is the notification area icon.
type Tray struct {
	// State returns the tooltip and icon color; it is polled every second.
	State func() (string, color.RGBA)
	// Menu builds the menu each time it opens.
	Menu func() []MenuItem
	// Quit handles a request from outside to close the application, such as
	// from Task Manager. It should cancel the context given to Run.
	Quit func()

	ctx     context.Context
	mu      sync.Mutex
	window  uintptr
	icons   map[color.RGBA]uintptr
	data    notifyIconData
	restart uint32 // message sent when the taskbar is recreated
}

func (t *Tray) icon(c color.RGBA) uintptr {
	if h, ok := t.icons[c]; ok {
		return h
	}
	data, err := Icon(iconSize, c)
	if err != nil {
		return 0
	}
	h, _, _ := createIconFromRes.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, iconVersion, iconSize, iconSize, 0)
	t.icons[c] = h
	return h
}

// refresh updates the icon and tooltip; add creates the icon.
func (t *Tray) refresh(add bool) bool {
	tip, c := t.State()

	t.mu.Lock()
	defer t.mu.Unlock()
	icon := t.icon(c)
	var next [128]uint16
	utf16Copy(next[:], tip)
	if !add && icon == t.data.Icon && next == t.data.Tip {
		return true
	}
	t.data.Icon, t.data.Tip = icon, next
	t.data.Flags = nifMessage | nifIcon | nifTip
	op := uintptr(nimModify)
	if add {
		op = nimAdd
	}
	ok, _, _ := notifyIcon.Call(op, pointer(&t.data))
	return ok != 0
}

// Notify shows a Windows notification. It does nothing before Run.
func (t *Tray) Notify(title, text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.window == 0 {
		return
	}
	data := t.data
	data.Flags = nifInfo
	data.InfoFlags = niifWarning
	utf16Copy(data.InfoTitle[:], title)
	utf16Copy(data.Info[:], text)
	notifyIcon.Call(nimModify, pointer(&data))
}

func appendItems(menu uintptr, items []MenuItem, actions *[]func()) {
	for _, item := range items {
		if item.Label == "" {
			appendMenu.Call(menu, mfSeparator, 0, 0)
			continue
		}
		flags := uintptr(mfString)
		if item.Checked {
			flags |= mfChecked
		}
		if item.Disabled {
			flags |= mfGrayed
		}
		label := windows.StringToUTF16Ptr(item.Label)
		if len(item.Submenu) > 0 {
			sub, _, _ := createPopupMenu.Call()
			appendItems(sub, item.Submenu, actions)
			appendMenu.Call(menu, flags|mfPopup, sub, uintptr(unsafe.Pointer(label)))
			continue
		}
		*actions = append(*actions, item.Action)
		id := uintptr(len(*actions))
		appendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(label)))
		if item.Default {
			setMenuDefaultItem.Call(menu, id, 0)
		}
	}
}

func (t *Tray) showMenu() {
	menu, _, _ := createPopupMenu.Call()
	defer destroyMenu.Call(menu)
	var actions []func()
	appendItems(menu, t.Menu(), &actions)

	var cursor struct{ x, y int32 }
	getCursorPos.Call(pointer(&cursor))
	// required so the menu closes when the user clicks elsewhere
	setForegroundWindow.Call(t.window)
	id, _, _ := trackPopupMenu.Call(menu, tpmReturnCmd|tpmRightButton, uintptr(cursor.x), uintptr(cursor.y), 0, t.window, 0)
	postMessage.Call(t.window, wmNull, 0, 0)
	if id > 0 && int(id) <= len(actions) && actions[id-1] != nil {
		go actions[id-1]()
	}
}

func (t *Tray) activate() {
	for _, item := range t.Menu() {
		if item.Default && item.Action != nil {
			go item.Action()
			return
		}
	}
}

func (t *Tray) handle(window, msg, wParam, lParam uintptr) uintptr {
	switch {
	case msg == wmTrayCallback && lParam == wmLButtonUp:
		t.activate()
	case msg == wmTrayCallback && lParam == wmRButtonUp:
		t.showMenu()
	case msg == wmTimer:
		t.refresh(false)
	case msg == uintptr(t.restart):
		t.refresh(true)
	case msg == wmClose && t.ctx.Err() == nil && t.Quit != nil:
		go t.Quit()
	case msg == wmClose:
		destroyWindow.Call(window)
	case msg == wmDestroy:
		notifyIcon.Call(nimDelete, pointer(&t.data))
		postQuitMessage.Call(0)
	default:
		r, _, _ := defWindowProc.Call(window, msg, wParam, lParam)
		return r
	}
	return 0
}

// Run shows the icon until ctx is cancelled.
func (t *Tray) Run(ctx context.Context) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	t.ctx = ctx
	t.icons = map[color.RGBA]uintptr{}
	instance, _, _ := getModuleHandle.Call(0)
	className := windows.StringToUTF16Ptr("LiveDelayControllerTray")
	class := windowClass{
		WndProc:   windows.NewCallback(t.handle),
		Instance:  instance,
		ClassName: className,
	}
	class.Size = uint32(unsafe.Sizeof(class))
	registerClassEx.Call(pointer(&class))

	taskbar, _, _ := registerWindowMessage.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))
	t.restart = uint32(taskbar)

	window, _, err := createWindowEx.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(className)),
		0, 0, 0, 0, 0, 0, 0, instance, 0)
	if window == 0 {
		return fmt.Errorf("create tray window: %w", err)
	}
	t.mu.Lock()
	t.window = window
	t.data = notifyIconData{Window: window, ID: 1, CallbackMessage: wmTrayCallback}
	t.data.Size = uint32(unsafe.Sizeof(t.data))
	t.mu.Unlock()

	if !t.refresh(true) {
		destroyWindow.Call(window)
		return errors.New("add tray icon")
	}
	setTimer.Call(window, 1, 1000, 0)
	stop := context.AfterFunc(ctx, func() { postMessage.Call(window, wmClose, 0, 0) })
	defer stop()

	var m message
	for {
		r, _, _ := getMessage.Call(pointer(&m), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		translateMessage.Call(pointer(&m))
		dispatchMessage.Call(pointer(&m))
	}
	t.mu.Lock()
	t.window = 0
	t.mu.Unlock()
	return nil
}
