package ui

// The system's own surfaces: the tray menu and the file dialog. Like the other
// native tests they appear on the screen, and they only send input to windows of
// the processes they started.

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	enumChildWindows = user32.NewProc("EnumChildWindows")
	sendMessageW     = user32.NewProc("SendMessageW")
)

const (
	wmSetText    = 0x000C
	wmKeyDown    = 0x0100
	wmLButtonUp  = 0x0202
	wmRButtonUp  = 0x0205
	trayCallback = 0x8000 + 1
	vkReturn     = 0x0D
	vkUp         = 0x26
	vkDown       = 0x28
	idOK         = 1
	idCancel     = 2
)

func className(h windows.HWND) string {
	name := make([]uint16, 64)
	if _, err := windows.GetClassName(h, &name[0], int32(len(name))); err != nil {
		return ""
	}
	return windows.UTF16ToString(name)
}

// topWindow returns the first top level window of one of the processes that has
// the class, visible or not.
func topWindow(class string, visible bool, pids ...int) windows.HWND {
	var found windows.HWND
	callback := windows.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		var owner uint32
		if _, err := windows.GetWindowThreadProcessId(h, &owner); err != nil {
			return 1
		}
		for _, pid := range pids {
			if int(owner) == pid && className(h) == class && (!visible || windows.IsWindowVisible(h)) {
				found = h
				return 0
			}
		}
		return 1
	})
	_ = windows.EnumWindows(callback, nil) // stopping early reports an error
	return found
}

func children(parent int) (pids []int) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		// Windows keeps the parent's number after it ended and reuses it: without
		// the age check csrss and wininit pass for children of the application
		if int(entry.ParentProcessID) == parent && startedSince(int(entry.ProcessID), suiteStarted) {
			pids = append(pids, int(entry.ProcessID))
		}
	}
	return pids
}

// chooseFromTray opens the menu and picks the entry reached by pressing a key a
// number of times.
func chooseFromTray(t *testing.T, tray windows.HWND, pid int, key uintptr, presses int) {
	t.Helper()
	postMessageW.Call(uintptr(tray), trayCallback, 0, wmRButtonUp)
	waitUntil(t, 10*time.Second, "the menu", func() bool { return topWindow("#32768", true, pid) != 0 })
	for range presses {
		postMessageW.Call(uintptr(tray), wmKeyDown, key, 0)
		time.Sleep(100 * time.Millisecond)
	}
	if topWindow("#32768", true, pid) == 0 {
		// the choice that follows is lost: something took the focus
		t.Log("the tray menu closed by itself before the choice")
	}
	postMessageW.Call(uintptr(tray), wmKeyDown, vkReturn, 0)
	waitUntil(t, 10*time.Second, "the menu to close", func() bool { return topWindow("#32768", true, pid) == 0 })
}

func TestTrayMenu(t *testing.T) {
	bin := nativeBinary(t)
	dir := scratchDir(t)
	a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: dir}
	writeConfig(t, dir, map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api, "defaultDelaySeconds": 30,
		"interface": map[string]any{"setupDone": true, "notifications": false}})
	engine := startProcess(t, nil, bin, "-config", filepath.Join(dir, "config.json"), "-no-window", "-no-hotkeys")
	attachLog(t, dir)
	a.waitReady()

	var tray windows.HWND
	waitUntil(t, 10*time.Second, "the tray", func() bool {
		tray = topWindow("LiveDelayControllerTray", false, engine.cmd.Process.Pid)
		return tray != 0
	})

	// a left click opens the window
	postMessageW.Call(uintptr(tray), trayCallback, 0, wmLButtonUp)
	var window windows.HWND
	waitUntil(t, 20*time.Second, "the window", func() bool {
		for _, pid := range children(engine.cmd.Process.Pid) {
			if h := windowOf(pid, ""); h != 0 {
				window = h
			}
		}
		return window != 0
	})
	postMessageW.Call(uintptr(window), wmClose, 0, 0)

	requested := func() float64 {
		var d struct{ RequestedSeconds float64 }
		if err := a.call("GET", "delay", nil, &d); err != nil {
			t.Fatal(err)
		}
		return d.RequestedSeconds
	}
	choose := func(key uintptr, presses int) {
		t.Helper()
		chooseFromTray(t, tray, engine.cmd.Process.Pid, key, presses)
	}
	// open, status (disabled, still highlighted), enable, return to live
	choose(vkDown, 3)
	waitUntil(t, 5*time.Second, "the delay from the menu", func() bool { return requested() == 30 })
	choose(vkDown, 4)
	waitUntil(t, 5*time.Second, "live from the menu", func() bool { return requested() == 0 })
	// the last entry exits; nothing is on air, so it does not ask
	choose(vkUp, 1)
	waitUntil(t, 15*time.Second, "the application to exit", func() bool { return !engine.running() })
}

func TestFileDialog(t *testing.T) {
	bin := nativeBinary(t)
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})
	picture := filepath.Join(t.TempDir(), "fundo.png")
	file, err := os.Create(picture)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, 320, 180))
	canvas.Set(1, 1, color.White)
	if err := png.Encode(file, canvas); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	p, b, _ := app.openWindow(bin)
	b.click("[data-page=transition]")
	const browse = "document.querySelector('#t-background').closest('.field').querySelector('[data-browse]')"
	b.until("the browse button", "!"+browse+".hidden")
	dialog := func() (h windows.HWND) {
		t.Helper()
		b.eval(browse+".click()", nil)
		waitUntil(t, 15*time.Second, "the file dialog", func() bool {
			h = topWindow("#32770", true, p.cmd.Process.Pid)
			return h != 0
		})
		time.Sleep(time.Second)
		return h
	}
	closed := func() {
		t.Helper()
		waitUntil(t, 10*time.Second, "the dialog to close", func() bool {
			return topWindow("#32770", true, p.cmd.Process.Pid) == 0
		})
		time.Sleep(500 * time.Millisecond)
	}

	postMessageW.Call(uintptr(dialog()), wmCommand, idCancel, 0)
	closed()
	if !b.is("document.querySelector('#t-background').value === ''") {
		t.Error("cancelling changed the field")
	}

	open := dialog()
	// the file name box is the edit control inside the dialog's combo box
	var name windows.HWND
	callback := windows.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		parent, _, _ := user32.NewProc("GetParent").Call(uintptr(h))
		if className(h) == "Edit" && className(windows.HWND(parent)) == "ComboBox" && windows.IsWindowVisible(h) {
			name = h
			return 0
		}
		return 1
	})
	enumChildWindows.Call(uintptr(open), callback, 0)
	if name == 0 {
		t.Fatal("no file name box in the dialog")
	}
	text, err := windows.UTF16PtrFromString(picture)
	if err != nil {
		t.Fatal(err)
	}
	sendMessageW.Call(uintptr(name), wmSetText, 0, uintptr(unsafe.Pointer(text)))
	postMessageW.Call(uintptr(open), wmCommand, idOK, 0)
	closed()
	b.until("the chosen file in the field", "document.querySelector('#t-background').value.endsWith('fundo.png')")
}
