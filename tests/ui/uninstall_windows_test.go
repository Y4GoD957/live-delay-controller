package ui

// Uninstalling and asking to delete the data too, as a user does: the dialogs
// are answered, not suppressed. It uses the real per user locations, so it only
// runs where the application has never been installed. LDC_SETUP_PUBLISHED names
// the installer.

import (
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

func TestUninstallRemovingTheData(t *testing.T) {
	setup := os.Getenv("LDC_SETUP_PUBLISHED")
	if setup == "" {
		t.Skip("LDC_SETUP_PUBLISHED is not set")
	}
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
	store, err := secrets.System()
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(install, "LiveDelayController.exe")
	silent := []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"}
	installIt := func() {
		t.Helper()
		if err := exec.Command(setup, silent...).Run(); err != nil {
			t.Fatalf("install: %v", err)
		}
	}
	start := func() *instance {
		t.Helper()
		a := &instance{t: t, ingest: "127.0.0.1:1935", api: "127.0.0.1:8750", dir: data}
		for _, address := range []string{a.ingest, a.api} {
			waitUntil(t, 20*time.Second, address+" to be free", func() bool {
				l, err := net.Listen("tcp", address)
				if err != nil {
					return false
				}
				l.Close()
				return true
			})
		}
		startProcess(t, nil, exe, "-no-hotkeys", "-no-window")
		a.waitReady()
		return a
	}

	installIt()
	a := start()
	destination := startSink(t)
	configure(a, destination.address)
	ids := a.platformIDs()
	var issued struct{ Token string }
	if err := a.call("POST", "integrations", map[string]any{"name": "Deck", "type": "streamdeck", "scopes": []string{"read", "delay"}}, &issued); err != nil {
		t.Fatal(err)
	}
	window := startProcess(t, nil, exe, "ui")
	waitUntil(t, 30*time.Second, "the window", func() bool { return windowOf(window.cmd.Process.Pid, "") != 0 })
	time.Sleep(3 * time.Second)
	postMessageW.Call(uintptr(windowOf(window.cmd.Process.Pid, "")), wmClose, 0, 0)
	waitUntil(t, 20*time.Second, "the window to close", func() bool { return !window.running() })

	// things that are not the application's
	decoys := []string{filepath.Join(data, "my-notes.txt"), filepath.Join(data, "my-export.json"),
		filepath.Join(os.Getenv("APPDATA"), "ldc-unrelated.txt")}
	for _, path := range decoys {
		if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	listing := func(when string) {
		var names []string
		entries, _ := os.ReadDir(data)
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Logf("data folder %s: %v", when, names)
	}
	listing("before")
	exitWithTray(t, "the installed application")

	// uninstall, answering yes to the confirmation and to deleting the data
	uninstall := exec.Command(filepath.Join(install, "unins000.exe"))
	if err := uninstall.Start(); err != nil {
		t.Fatal(err)
	}
	isUninstaller := func(name string) bool {
		n := strings.ToLower(name)
		return n == "unins000.exe" || strings.HasPrefix(n, "_iu") || n == "_unins.tmp"
	}
	answered := 0
	waitUntil(t, 2*time.Minute, "the uninstaller", func() bool {
		if w := topWindow("#32770", true, processes(isUninstaller)...); w != 0 {
			answered++
			postMessageW.Call(uintptr(w), wmCommand, idYes, 0)
			postMessageW.Call(uintptr(w), wmCommand, 1, 0) // the closing OK
			time.Sleep(2 * time.Second)
		}
		_, err := os.Stat(exe)
		return os.IsNotExist(err) && len(processes(isUninstaller)) == 0
	})
	_ = uninstall.Wait()
	t.Logf("dialogs answered: %d", answered)
	listing("after")
	if _, err := os.Stat(filepath.Join(data, "config.json")); err == nil {
		t.Fatal("the settings are still there: deleting was not chosen")
	}

	for _, name := range []string{"config.json", "config.json.bak", "api-token", "logs", "webview2", "updates", "integrations.json", "window.json"} {
		if _, err := os.Stat(filepath.Join(data, name)); err == nil {
			t.Errorf("left behind: %s", name)
		}
	}
	for _, id := range append([]string{"obs-websocket"}, ids...) {
		if _, err := store.Get(id); err == nil {
			t.Errorf("stored secret left behind: %s", id)
		}
	}
	for _, path := range decoys {
		if got, err := os.ReadFile(path); err != nil || string(got) != "keep me" {
			t.Errorf("a file that is not the application's was touched: %s: %v", path, err)
		}
	}

	// does an authorization the user asked to delete survive a reinstall?
	installIt()
	b := start()
	req, err := http.NewRequest("GET", "http://"+b.api+"/api/integration/state", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+issued.Token)
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	t.Logf("the old integration token after reinstalling: %s", res.Status)
	if res.StatusCode == http.StatusOK {
		t.Error("an integration authorized before the data was deleted still works")
	}
	exitWithTray(t, "the reinstalled application")
	if err := exec.Command(filepath.Join(install, "unins000.exe"), silent...).Run(); err != nil {
		t.Errorf("final uninstall: %v", err)
	}
}
