package ui

// Updating an installed older release with the new installer: everything the
// user configured stays, and nothing is replaced while a broadcast is running.
// Like TestInstalledApplication it uses the real per user locations, so it only
// runs where the application has never been installed, and removes it after.

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

const obsTestPassword = "ui-test-fake-obs-password"

// configured reads back what a user can set. OBS status is left out: it is not a
// setting.
func configured(a *instance) map[string]any {
	a.t.Helper()
	read := func(path string) any {
		a.t.Helper()
		var v any
		if err := a.call("GET", path, nil, &v); err != nil {
			a.t.Fatalf("read %s: %v", path, err)
		}
		return v
	}
	obs := read("obs").(map[string]any)
	delete(obs, "status")
	platforms := read("platforms").([]any)
	for _, p := range platforms {
		fields := p.(map[string]any)
		for name := range fields {
			if name != "id" && name != "name" && name != "url" && name != "enabled" {
				delete(fields, name) // live figures
			}
		}
	}
	return map[string]any{"settings": read("settings"), "transition": read("transition"), "obs": obs, "platforms": platforms}
}

// kept reports every value of before that is missing or different in after.
// A newer version may add settings.
func kept(t *testing.T, path string, before, after any) {
	t.Helper()
	if fields, ok := before.(map[string]any); ok {
		now, ok := after.(map[string]any)
		if !ok {
			t.Errorf("%s: %v became %v", path, before, after)
			return
		}
		for name, value := range fields {
			kept(t, path+"."+name, value, now[name])
		}
		return
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("%s: %v became %v", path, before, after)
	}
}

// configure changes every kind of preference away from its default.
func configure(a *instance, destination string) {
	a.t.Helper()
	send := func(method, path string, body any) {
		a.t.Helper()
		if err := a.call(method, path, body, nil); err != nil {
			a.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	var settings map[string]any
	if err := a.call("GET", "settings", nil, &settings); err != nil {
		a.t.Fatal(err)
	}
	settings["defaultDelaySeconds"] = 45
	settings["protectionDelaySeconds"] = 90
	settings["presets"] = []int{7, 45, 90}
	settings["hotkeys"] = []map[string]any{{"keys": "Ctrl+Alt+F5", "action": "enable", "seconds": 45}}
	ui := settings["interface"].(map[string]any)
	// only what the old version knows
	for name, value := range map[string]any{"language": "en", "theme": "light", "setupDone": true,
		"minimizeToTray": true, "notifications": false} {
		if _, ok := ui[name]; ok {
			ui[name] = value
		}
	}
	send("PUT", "settings", settings)
	send("PUT", "transition", map[string]any{"text": "Back soon", "backgroundColor": "#203040", "countdown": false})
	send("PUT", "obs", map[string]any{"enabled": false, "address": "127.0.0.1:4477", "password": obsTestPassword})
	send("POST", "platforms", map[string]any{"name": "Local test server", "url": "rtmp://" + destination + "/live",
		"streamKey": fakeKey, "enabled": true})
}

// exitWithTray chooses Exit in the tray menu, as a user does, and waits.
const vkEscape = 0x1B

func exitWithTray(t *testing.T, which string) {
	t.Helper()
	var engine int
	var tray windows.HWND
	waitUntil(t, 15*time.Second, "the tray of "+which, func() bool {
		for _, pid := range running() {
			if h := topWindow("LiveDelayControllerTray", false, pid); h != 0 {
				engine, tray = pid, h
			}
		}
		return tray != 0
	})
	// A window that has just opened takes the focus and closes the menu before
	// the choice arrives. The choice is made again only while the application
	// never received it: an exit that started and hangs still fails.
	log := filepath.Join(os.Getenv("APPDATA"), "LiveDelayController", "logs", "ldc.log")
	requests := func() int {
		data, _ := os.ReadFile(log)
		return strings.Count(string(data), "exit requested")
	}
	before := requests()
	for attempt := 1; attempt <= 3 && requests() == before; attempt++ {
		// versions before alpha.4 do not log the request: a tray that is gone
		// means they took it and are still closing
		if attempt > 1 && topWindow("LiveDelayControllerTray", false, engine) == 0 {
			break
		}
		if attempt > 1 {
			t.Logf("%s did not receive the choice; opening the menu again", which)
			time.Sleep(2 * time.Second)
		}
		// like chooseFromTray, but a choice that is lost may also leave the
		// menu open with nothing selected: close it and start again
		postMessageW.Call(uintptr(tray), trayCallback, 0, wmRButtonUp)
		waitUntil(t, 10*time.Second, "the menu", func() bool { return topWindow("#32768", true, engine) != 0 })
		postMessageW.Call(uintptr(tray), wmKeyDown, vkUp, 0)
		time.Sleep(100 * time.Millisecond)
		postMessageW.Call(uintptr(tray), wmKeyDown, vkReturn, 0)
		for deadline := time.Now().Add(3 * time.Second); requests() == before && len(running()) != 0 &&
			time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		}
		if requests() == before && topWindow("#32768", true, engine) != 0 {
			postMessageW.Call(uintptr(tray), wmKeyDown, vkEscape, 0)
		}
	}
	waitUntil(t, 20*time.Second, which+" to exit", func() bool { return len(running()) == 0 })
}

func TestUpgradeKeepsTheUsersSetup(t *testing.T) {
	setup, old := os.Getenv("LDC_SETUP"), os.Getenv("LDC_SETUP_OLD")
	if setup == "" || old == "" {
		t.Skip("set LDC_SETUP to the new installer and LDC_SETUP_OLD to an older one")
	}
	newVersion := os.Getenv("LDC_SETUP_VERSION")
	data := filepath.Join(os.Getenv("APPDATA"), "LiveDelayController")
	install := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Live Delay Controller")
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
	store, err := secrets.System()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("obs-websocket"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatal("an OBS password is already stored: refusing to touch it")
	}
	for _, address := range []string{"127.0.0.1:1935", "127.0.0.1:8750"} {
		l, err := net.Listen("tcp", address)
		if err != nil {
			t.Fatalf("%s is in use", address)
		}
		l.Close()
	}

	exe := filepath.Join(install, "LiveDelayController.exe")
	uninstaller := filepath.Join(install, "unins000.exe")
	silently := func(path string) error {
		return exec.Command(path, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART").Run()
	}
	var stored []string // credential entries this run created
	t.Cleanup(func() {
		for _, pid := range running() { // none were running before the test
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
				_ = p.Release()
			}
		}
		time.Sleep(time.Second)
		for _, id := range stored {
			if err := store.Delete(id); err != nil && !errors.Is(err, secrets.ErrNotFound) {
				t.Errorf("remove test credential %s: %v", id, err)
			}
		}
		if _, err := os.Stat(uninstaller); err == nil {
			if err := silently(uninstaller); err != nil {
				t.Errorf("uninstall: %v", err)
			}
			time.Sleep(3 * time.Second)
		}
		// created by this run, as checked above
		if err := removeAllWhenReleased(data); err != nil {
			t.Error(err)
		}
	})

	attachLog(t, data) // registered last, so it reads the log before it is removed
	if err := silently(old); err != nil {
		t.Fatalf("installing the old version: %v", err)
	}
	a := &instance{t: t, ingest: "127.0.0.1:1935", api: "127.0.0.1:8750", dir: data}
	engine := startProcess(t, nil, exe, "-no-hotkeys")
	a.waitReady()
	destination := startSink(t)
	configure(a, destination.address)
	ids := a.platformIDs()
	if len(ids) != 1 {
		t.Fatalf("destinations: %v", ids)
	}
	stored = []string{"obs-websocket", ids[0]}
	before := configured(a)

	// while on air, neither the new installer nor the uninstaller may act
	stop := a.publish()
	waitUntil(t, 45*time.Second, "the broadcast", func() bool { return destination.count() > 0 })
	exits := func(path string) {
		t.Helper()
		var exit *exec.ExitError
		if err := silently(path); !errors.As(err, &exit) {
			t.Errorf("%s ran during a broadcast: %v", filepath.Base(path), err)
		}
	}
	exits(setup)
	exits(uninstaller)
	if !engine.running() || !a.status().OutputsRunning || destination.count() != 1 {
		t.Fatalf("the broadcast was disturbed: %d sessions", destination.count())
	}
	stop()
	time.Sleep(7 * time.Second) // off air, so exiting does not ask
	exitWithTray(t, "the old version")

	// the update, clicked through as a user does; it opens the application
	completeSetup(t, setup)
	waitUntil(t, 30*time.Second, "the application after updating", func() bool { return len(running()) > 0 })
	a.waitReady()
	var about struct{ Version string }
	if err := a.call("GET", "about", nil, &about); err != nil {
		t.Fatal(err)
	}
	if newVersion != "" && about.Version != newVersion {
		t.Errorf("version %q, want %q", about.Version, newVersion)
	}
	t.Logf("updated to %s", about.Version)
	kept(t, "", before, configured(a))
	for id, want := range map[string]string{"obs-websocket": obsTestPassword, ids[0]: fakeKey} {
		if got, err := store.Get(id); err != nil || got != want {
			t.Errorf("stored secret %s was not kept: %v", id, err)
		}
	}
	exitWithTray(t, "the new version")

	// uninstalling keeps the settings and keys unless the user asks otherwise
	if err := silently(uninstaller); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	waitUntil(t, 30*time.Second, "the uninstaller", func() bool {
		_, err := os.Stat(install)
		return err != nil
	})
	if _, err := os.Stat(filepath.Join(data, "config.json")); err != nil {
		t.Errorf("settings after uninstalling: %v", err)
	}
	if got, err := store.Get(ids[0]); err != nil || got != fakeKey {
		t.Errorf("stream key after uninstalling: %v", err)
	}
}
