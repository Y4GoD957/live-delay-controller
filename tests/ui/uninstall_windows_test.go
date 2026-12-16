package ui

// Uninstalling as a user does, with the dialogs answered and not suppressed,
// and what is left for the next installation. It uses the real per user
// locations, so it only runs where the application has never been installed.
// LDC_SETUP names the installer; LDC_SETUP_PUBLISHED, optional, an earlier
// release whose removal left integration credentials behind.

import (
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

func TestUninstallAndReinstall(t *testing.T) {
	setup := os.Getenv("LDC_SETUP")
	if setup == "" {
		t.Skip("LDC_SETUP is not set to the installer")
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
	uninstaller := filepath.Join(install, "unins000.exe")
	silent := []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"}
	decoys := []string{filepath.Join(data, "my-notes.txt"), filepath.Join(data, "my-export.json"),
		filepath.Join(os.Getenv("APPDATA"), "ldc-unrelated.txt")}

	installIt := func(installer string) {
		t.Helper()
		if err := exec.Command(installer, silent...).Run(); err != nil {
			t.Fatalf("install: %v", err)
		}
	}
	isUninstaller := func(name string) bool {
		n := strings.ToLower(name)
		return n == "unins000.exe" || strings.HasPrefix(n, "_iu") || n == "_unins.tmp"
	}
	// gone waits for the uninstaller too: it deletes itself after the files, and
	// an installation started before that is given another uninstaller's name
	gone := func() bool {
		for _, path := range []string{exe, uninstaller} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				return false
			}
		}
		return len(processes(isUninstaller)) == 0
	}
	uninstallKeepingData := func() {
		t.Helper()
		if err := exec.Command(uninstaller, silent...).Run(); err != nil {
			t.Fatalf("uninstall: %v", err)
		}
		waitUntil(t, time.Minute, "the uninstaller", gone)
	}
	// uninstallRemovingData answers yes to every question, and reports how many
	// dialogs there were
	uninstallRemovingData := func() int {
		t.Helper()
		cmd := exec.Command(uninstaller)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		seen := map[windows.HWND]bool{}
		waitUntil(t, 2*time.Minute, "the uninstaller", func() bool {
			if w := topWindow("#32770", true, processes(isUninstaller)...); w != 0 {
				seen[w] = true
				postMessageW.Call(uintptr(w), wmCommand, idYes, 0)
				postMessageW.Call(uintptr(w), wmCommand, 1, 0) // an OK button
				time.Sleep(2 * time.Second)
			}
			return gone()
		})
		_ = cmd.Wait()
		return len(seen)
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
	authorize := func(a *instance) string {
		t.Helper()
		var issued struct{ Token string }
		if err := a.call("POST", "integrations", map[string]any{"name": "Deck", "type": "streamdeck", "scopes": []string{"read", "delay"}}, &issued); err != nil {
			t.Fatal(err)
		}
		return issued.Token
	}
	answer := func(a *instance, token string) int {
		t.Helper()
		req, err := http.NewRequest("GET", "http://"+a.api+"/api/integration/state", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	// use configures the running application, opens its window once and
	// authorizes an integration
	use := func(a *instance) (token string, ids []string) {
		t.Helper()
		destination := startSink(t)
		configure(a, destination.address)
		ids = a.platformIDs()
		token = authorize(a)
		if code := answer(a, token); code != http.StatusOK {
			t.Fatalf("a new token: status %d", code)
		}
		window := startProcess(t, nil, exe, "ui")
		waitUntil(t, 30*time.Second, "the window", func() bool { return windowOf(window.cmd.Process.Pid, "") != 0 })
		time.Sleep(3 * time.Second)
		postMessageW.Call(uintptr(windowOf(window.cmd.Process.Pid, "")), wmClose, 0, 0)
		waitUntil(t, 20*time.Second, "the window to close", func() bool { return !window.running() })
		return token, ids
	}
	checkRemoved := func(ids []string) {
		t.Helper()
		for _, name := range []string{"config.json", "config.json.bak", "api-token", "logs", "webview2", "updates",
			"window.json", "integrations.json", "integrations.json.tmp", "integrations.json.damaged"} {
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
	}
	t.Cleanup(func() {
		// all of it was created by this run, as checked above
		if _, err := os.Stat(exe); err == nil {
			_ = exec.Command(exe, "-remove-data", "-no-tray").Run()
			_ = exec.Command(uninstaller, silent...).Run()
			waitUntil(t, time.Minute, "the uninstaller", gone)
		}
		for _, path := range decoys {
			_ = os.Remove(path)
		}
		if err := removeAllWhenReleased(data); err != nil {
			t.Error(err)
		}
	})

	var earlier string // a token whose deletion was asked for and not done
	if published := os.Getenv("LDC_SETUP_PUBLISHED"); published != "" {
		installIt(published)
		a := start()
		earlier, _ = use(a)
		exitWithTray(t, "the earlier release")
		uninstallRemovingData()
		if _, err := os.Stat(filepath.Join(data, "integrations.json")); err != nil {
			t.Log("the earlier release left no credentials behind")
		}
		installIt(setup)
		a = start()
		if code := answer(a, earlier); code != http.StatusUnauthorized {
			t.Errorf("a token left by an earlier removal: status %d", code)
		}
		exitWithTray(t, "the application")
		uninstallRemovingData()
	}

	// a complete removal, then a reinstallation
	installIt(setup)
	a := start()
	old, ids := use(a)
	for _, path := range decoys {
		if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	exitWithTray(t, "the installed application")
	questions := uninstallRemovingData()
	checkRemoved(ids)

	installIt(setup)
	a = start()
	if code := answer(a, old); code != http.StatusUnauthorized {
		t.Errorf("a token removed with the application: status %d", code)
	}
	fresh, ids := use(a)
	exitWithTray(t, "the reinstalled application")

	// keeping the settings keeps the authorization
	uninstallKeepingData()
	installIt(setup)
	a = start()
	if code := answer(a, fresh); code != http.StatusOK {
		t.Errorf("a token after keeping the settings: status %d", code)
	}
	if got := a.platformIDs(); strings.Join(got, ",") != strings.Join(ids, ",") {
		t.Errorf("destinations after keeping the settings: %v, want %v", got, ids)
	}
	exitWithTray(t, "the application with its settings kept")

	// a file that cannot be deleted is reported, and its tokens stop working
	held, err := os.Open(filepath.Join(data, "integrations.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := uninstallRemovingData(); got != questions+1 {
		t.Errorf("%d dialogs for an incomplete removal and %d for a complete one", got, questions)
	}
	held.Close()
	installIt(setup)
	a = start()
	if code := answer(a, fresh); code != http.StatusUnauthorized {
		t.Errorf("a token after an incomplete removal: status %d", code)
	}
	exitWithTray(t, "the last installation")
}
