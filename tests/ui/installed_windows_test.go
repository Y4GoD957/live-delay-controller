package ui

// The whole path of a new user with the real installer: install, open from the
// Start menu, set up, broadcast to a local destination, change the delay, close
// to the tray, reopen and exit. It uses the real per user locations, so it only
// runs where the application has never been installed, and removes it after.

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	wmGetText = 0x000D
	bmClick   = 0x00F5
	idYes     = 6

	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{6F0B8B0A-3C1E-4C57-9B8F-2D7C1B9A4E31}_is1`
)

// processes returns the running processes whose executable name matches.
func processes(match func(name string) bool) (pids []int) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if match(windows.UTF16ToString(entry.ExeFile[:])) {
			pids = append(pids, int(entry.ProcessID))
		}
	}
	return pids
}

func running() []int {
	return processes(func(name string) bool { return strings.EqualFold(name, "LiveDelayController.exe") })
}

func controlText(h windows.HWND) string {
	var text [128]uint16
	sendMessageW.Call(uintptr(h), wmGetText, uintptr(len(text)), uintptr(unsafe.Pointer(&text[0])))
	return strings.ReplaceAll(windows.UTF16ToString(text[:]), "&", "")
}

// clickThrough presses the button that moves a setup window forward and returns
// its label, or "" when there is none to press.
func clickThrough(window windows.HWND) (label string) {
	callback := windows.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(uintptr(h))
		if className(h) != "TNewButton" || !windows.IsWindowVisible(h) || enabled == 0 {
			return 1
		}
		text := controlText(h)
		for _, forward := range []string{"OK", "Avançar", "Instalar", "Concluir", "Next", "Install", "Finish"} {
			if strings.HasPrefix(text, forward) {
				label = text
				postMessageW.Call(uintptr(h), bmClick, 0, 0)
				return 0
			}
		}
		return 1
	})
	enumChildWindows.Call(uintptr(window), callback, 0)
	return label
}

// completeSetup opens an installer as Explorer does and presses its buttons
// until it ends. Its last page starts the application.
func completeSetup(t *testing.T, setup string) {
	t.Helper()
	// explorer reports a failure exit code even when it opens the file
	_ = exec.Command("explorer.exe", setup).Run()
	temporary := strings.TrimSuffix(filepath.Base(setup), ".exe") + ".tmp"
	var pids []int
	waitUntil(t, 30*time.Second, "the installer", func() bool {
		pids = processes(func(name string) bool { return strings.EqualFold(name, temporary) })
		return len(pids) > 0
	})
	var pages []string
	waitUntil(t, 2*time.Minute, "the installation", func() bool {
		window := topWindow("TWizardForm", true, pids...)
		if window == 0 {
			window = topWindow("TSelectLanguageForm", true, pids...)
		}
		if window != 0 {
			if label := clickThrough(window); label != "" {
				pages = append(pages, label)
				time.Sleep(1200 * time.Millisecond)
			}
		}
		return len(processes(func(name string) bool { return strings.EqualFold(name, temporary) })) == 0
	})
	t.Logf("installer buttons pressed: %v", pages)
}

func TestInstalledApplication(t *testing.T) {
	setup := os.Getenv("LDC_SETUP")
	if setup == "" {
		t.Skip("LDC_SETUP is not set to the installer")
	}
	data := filepath.Join(os.Getenv("APPDATA"), "LiveDelayController")
	install := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Live Delay Controller")
	menu := filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Live Delay Controller`)
	if k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE); err == nil {
		k.Close()
		t.Fatal("the application is already installed: refusing to touch it")
	}
	for _, path := range []string{data, install} {
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("%s already exists: refusing to touch it", path)
		}
	}
	if len(running()) != 0 {
		t.Fatal("the application is already running")
	}
	for _, address := range []string{"127.0.0.1:1935", "127.0.0.1:8750"} {
		l, err := net.Listen("tcp", address)
		if err != nil {
			t.Fatalf("%s is in use", address)
		}
		l.Close()
	}
	exe := filepath.Join(install, "LiveDelayController.exe")
	stopAll := func() {
		for _, pid := range running() { // none were running before the test
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
				_ = p.Release()
			}
		}
		time.Sleep(time.Second)
	}
	t.Cleanup(func() {
		saveEvidence(t, data)
		stopAll()
		if _, err := os.Stat(exe); err == nil {
			if out, err := exec.Command(exe, "-remove-data", "-no-tray").CombinedOutput(); err != nil {
				t.Errorf("remove data: %v: %s", err, out)
			}
			if err := exec.Command(filepath.Join(install, "unins000.exe"), "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART").Run(); err != nil {
				t.Errorf("uninstall: %v", err)
			}
			// it removes the folder a moment after the files
			waitUntil(t, 30*time.Second, "the uninstaller", func() bool {
				_, err := os.Stat(install)
				return err != nil
			})
		}
		// created by this run, as checked above
		if err := removeAllWhenReleased(data); err != nil {
			t.Error(err)
		}
	})

	// 1 and 2: open the installer as Explorer does and complete it
	completeSetup(t, setup)
	for _, path := range []string{exe, filepath.Join(menu, "Live Delay Controller.lnk"), filepath.Join(install, "Guia-de-uso.html")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("not installed: %v", err)
		}
	}

	healthy := &instance{t: t, ingest: "127.0.0.1:1935", api: "127.0.0.1:8750", dir: data}
	exits := 0
	exitFromTray := func(confirm bool) {
		t.Helper()
		exits++
		var engine int
		var tray windows.HWND
		waitUntil(t, 15*time.Second, "the tray", func() bool {
			for _, pid := range running() {
				if h := topWindow("LiveDelayControllerTray", false, pid); h != 0 {
					engine, tray = pid, h
				}
			}
			return tray != 0
		})
		chooseFromTray(t, tray, engine, vkUp, 1)
		if confirm {
			var question windows.HWND
			waitUntil(t, 15*time.Second, "the confirmation", func() bool {
				question = topWindow("#32770", true, engine)
				return question != 0
			})
			postMessageW.Call(uintptr(question), wmCommand, idYes, 0)
		}
		for deadline := time.Now().Add(20 * time.Second); len(running()) != 0; time.Sleep(200 * time.Millisecond) {
			if time.Now().After(deadline) {
				for _, pid := range running() {
					t.Logf("still running: pid %d, engine %v, tray %v, window %v, menu %v", pid, pid == engine,
						topWindow("LiveDelayControllerTray", false, pid) != 0, windowOf(pid, "") != 0, topWindow("#32768", true, pid) != 0)
				}
				t.Fatalf("exit %d: the application did not exit", exits)
			}
		}
	}
	windowShown := func() (h windows.HWND) {
		for _, pid := range running() {
			if w := windowOf(pid, ""); w != 0 && className(w) != "#32770" {
				h = w
			}
		}
		return h
	}

	// the installer's last page opens the application
	waitUntil(t, 30*time.Second, "the application after installing", func() bool { return windowShown() != 0 })
	exitFromTray(false)
	if os.Getenv("LDC_SETUP_EXIT_ONLY") != "" {
		return // repeating the install and first exit alone, for issue #24
	}

	// 3: the Start menu shortcut
	_ = exec.Command("explorer.exe", filepath.Join(menu, "Live Delay Controller.lnk")).Run()
	waitUntil(t, 30*time.Second, "the window from the Start menu", func() bool { return windowShown() != 0 })
	healthy.waitReady()
	exitFromTray(false)

	// 4 to 10 need to see inside the window: the same executable, started the way
	// the shortcut starts it, with DevTools allowed
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	engine := startProcess(t, debugPort(t, port), exe)
	healthy.waitReady()
	b := attach(t, port)
	b.until("the assistant", "document.querySelector('#wizard[open]')")
	destination := startSink(t)

	next := func(step string) {
		t.Helper()
		b.click("#w-next")
		b.until("step "+step, "!document.querySelector('#wizard [data-step="+step+"]').hidden")
	}
	next("obs")
	b.until("the OBS server address", "document.querySelector('#w-server').textContent === 'rtmp://127.0.0.1:1935/live'")
	next("platforms")
	b.click("#w-add-platform")
	b.fill("#p-name", "Local test server")
	b.fill("#p-url", "rtmp://"+destination.address+"/live")
	b.fill("#p-key", fakeKey)
	b.click("#platform-form button[type=submit]")
	b.until("the destination listed", "document.querySelector('#w-platforms').textContent.includes('Local test server')")
	next("delay")
	b.fill("#w-default", "20")
	next("hotkeys")
	next("test")
	stop := healthy.publish()
	waitUntil(t, 30*time.Second, "video from OBS", func() bool { return healthy.status().Ingest.Publishing })
	time.Sleep(3 * time.Second)
	if destination.count() != 0 {
		t.Fatal("the assistant sent video to the destination")
	}
	next("done")
	b.click("#w-next") // finish
	b.until("the assistant closed", "!document.querySelector('#wizard').open")
	stop()
	waitUntil(t, 45*time.Second, "the hold to end", func() bool { return !healthy.status().OutputsHeld })
	healthy.publish()
	waitUntil(t, 30*time.Second, "the broadcast", func() bool { return destination.count() > 0 })

	// 7: delay on and off with the buttons
	b.click("#nav [data-page=overview]")
	b.click(inPage + `[data-seconds="5"]`)
	b.until("delayed", modeIs("delayed"))
	b.click(inPage + "[data-role=live]")
	b.until("live", modeIs("normal"))

	// 8 and 9: close to the tray, reopen with a click on the icon
	var window windows.HWND
	waitUntil(t, 10*time.Second, "the window", func() bool { window = windowShown(); return window != 0 })
	postMessageW.Call(uintptr(window), wmClose, 0, 0)
	waitUntil(t, 20*time.Second, "the window to close", func() bool { return windowShown() == 0 })
	time.Sleep(2 * time.Second)
	if !engine.running() || !healthy.status().OutputsRunning {
		t.Fatal("closing the window ended the broadcast")
	}
	tray := topWindow("LiveDelayControllerTray", false, engine.cmd.Process.Pid)
	postMessageW.Call(uintptr(tray), trayCallback, 0, wmLButtonUp)
	waitUntil(t, 30*time.Second, "the window again", func() bool { return windowShown() != 0 })
	b = attach(t, port)
	b.until("the interface again", "document.querySelector('#nav [data-page]') && document.querySelector('#page-title').textContent")
	time.Sleep(2 * time.Second)
	if b.is("document.querySelector('#wizard').open") {
		t.Error("the assistant opened again")
	}
	var settings struct{ DefaultDelaySeconds int }
	if err := healthy.call("GET", "settings", nil, &settings); err != nil || settings.DefaultDelaySeconds != 20 {
		t.Errorf("the assistant's choice was not kept: %+v %v", settings, err)
	}
	if destination.count() != 1 {
		t.Errorf("the destination saw %d sessions", destination.count())
	}

	// 10: exit while on air asks first
	exitFromTray(true)
}

// saveEvidence keeps what a failed run leaves behind before the cleanup removes
// it: the application's own log (it never holds keys or tokens) and which
// processes were still running. It does nothing unless LDC_UI_EVIDENCE names a
// folder, and changes no assertion.
func saveEvidence(t *testing.T, data string) {
	dir := os.Getenv("LDC_UI_EVIDENCE")
	if dir == "" || !t.Failed() {
		return
	}
	dir = filepath.Join(dir, fmt.Sprintf("%s-%d", t.Name(), time.Now().UnixNano()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Logf("evidence: %v", err)
		return
	}
	if b, err := os.ReadFile(filepath.Join(data, "logs", "ldc.log")); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "ldc.log"), b, 0o644)
	} else {
		t.Logf("evidence: no application log: %v", err)
	}
	_ = os.WriteFile(filepath.Join(dir, "running.txt"), []byte(fmt.Sprint("processes still running: ", running(), "\n")), 0o644)
	t.Logf("evidence saved in %s (running: %v)", dir, running())
}
