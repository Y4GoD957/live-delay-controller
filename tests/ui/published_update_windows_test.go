package ui

// The graphical update of an installed older release to a published one, through
// the interface and the real releases of this project. Like the upgrade test it
// uses the real per user locations, so it only runs where the application has
// never been installed, and removes it after.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

func fileSHA256(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestGraphicalUpdateToThePublishedRelease(t *testing.T) {
	old, want, wantSum := os.Getenv("LDC_SETUP_OLD"), os.Getenv("LDC_UPDATE_VERSION"), os.Getenv("LDC_UPDATE_SHA256")
	if old == "" || want == "" || wantSum == "" {
		t.Skip("set LDC_SETUP_OLD, LDC_UPDATE_VERSION and LDC_UPDATE_SHA256")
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
	var stored []string
	t.Cleanup(func() {
		for _, pid := range running() { // none were running before the test
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
				_ = p.Release()
			}
		}
		time.Sleep(3 * time.Second)
		for _, id := range stored {
			if err := store.Delete(id); err != nil && !errors.Is(err, secrets.ErrNotFound) {
				t.Errorf("remove test credential %s: %v", id, err)
			}
		}
		if _, err := os.Stat(uninstaller); err == nil {
			if err := exec.Command(uninstaller, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART").Run(); err != nil {
				t.Errorf("uninstall: %v", err)
			}
			time.Sleep(3 * time.Second)
		}
		if err := os.RemoveAll(data); err != nil {
			t.Logf("leftover data on this throwaway machine: %v", err)
		}
	})

	if err := exec.Command(old, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART").Run(); err != nil {
		t.Fatalf("installing the old version: %v", err)
	}
	a := &instance{t: t, ingest: "127.0.0.1:1935", api: "127.0.0.1:8750", dir: data}
	startProcess(t, nil, exe, "-no-hotkeys")
	a.waitReady()
	destination := startSink(t)
	configure(a, destination.address)
	ids := a.platformIDs()
	if len(ids) != 1 {
		t.Fatalf("destinations: %v", ids)
	}
	stored = []string{"obs-websocket", ids[0]}

	type updateState struct {
		Current, Status, Error string
		Installable            bool
		Latest                 *struct{ Version, Channel string }
	}
	state := func() (s updateState) {
		if err := a.call("GET", "update", nil, &s); err != nil {
			t.Fatalf("update state: %v", err)
		}
		return s
	}
	await := func(limit time.Duration, status string) updateState {
		t.Helper()
		var s updateState
		waitUntil(t, limit, "the status "+status, func() bool {
			s = state()
			if s.Error != "" {
				t.Fatalf("update: %s (%s)", s.Error, s.Status)
			}
			return s.Status == status
		})
		return s
	}

	b := startBrowser(t)
	b.viewport(1180, 900, 1)
	b.open(a.url())
	b.until("the interface", "document.querySelector('#nav [data-page]')")
	b.click("#nav [data-page=about]")
	b.until("the channel", "document.querySelector('#update-channel').value === 'stable'")
	if s := state(); !s.Installable {
		t.Fatalf("the installed copy cannot update itself: %+v", s)
	}
	t.Logf("installed version %s", state().Current)

	// someone on the stable channel is not offered an experimental release
	b.click("#update-check")
	if s := await(time.Minute, "upToDate"); s.Latest != nil {
		t.Fatalf("stable channel was offered %+v", s.Latest)
	}
	t.Log("stable channel: nothing offered")

	b.fill("#update-channel", "alpha")
	waitUntil(t, 10*time.Second, "the saved channel", func() bool {
		var s struct{ Updates struct{ Channel string } }
		return a.call("GET", "settings", nil, &s) == nil && s.Updates.Channel == "alpha"
	})
	before := configured(a)
	beforeFile := settingsFile(t, data)
	b.click("#update-check")
	s := await(time.Minute, "available")
	if s.Latest == nil || s.Latest.Version != want || s.Latest.Channel != "alpha" {
		t.Fatalf("offered %+v, want %s", s.Latest, want)
	}
	t.Logf("alpha channel: offered %s as %s", s.Latest.Version, s.Latest.Channel)
	b.click("#update-download")
	await(5*time.Minute, "ready")
	t.Log("downloaded and verified")
	b.click("#update-install")
	b.click("#confirm-yes")

	// the application starts the installer and closes; the wizard is clicked
	// through as a user does, and its last page opens the new version
	temporary := "LiveDelayController-" + want + "-setup.tmp"
	isInstaller := func(name string) bool { return strings.EqualFold(name, temporary) }
	var pids []int
	waitUntil(t, time.Minute, "the installer", func() bool {
		pids = processes(isInstaller)
		return len(pids) > 0
	})
	var pages []string
	waitUntil(t, 3*time.Minute, "the installation", func() bool {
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
		return len(processes(isInstaller)) == 0
	})
	t.Logf("installer buttons pressed: %v", pages)

	waitUntil(t, time.Minute, "the application after updating", func() bool { return len(running()) > 0 })
	var about struct{ Version string }
	waitUntil(t, time.Minute, "the new version", func() bool {
		token, err := os.ReadFile(filepath.Join(data, "api-token"))
		if err != nil {
			return false
		}
		a.token = strings.TrimSpace(string(token))
		return a.call("GET", "about", nil, &about) == nil && about.Version == want
	})
	if got := fileSHA256(t, exe); got != wantSum {
		t.Errorf("installed executable %s, want %s", got, wantSum)
	}
	t.Logf("updated to %s, executable %s", about.Version, fileSHA256(t, exe))
	kept(t, "", before, configured(a))
	// the settings file: every value the old version wrote is still there, the
	// schema is the same or newer, and the new settings are written on a save
	afterFile := settingsFile(t, data)
	kept(t, "file", beforeFile, afterFile)
	var settings map[string]any
	if err := a.call("GET", "settings", nil, &settings); err != nil {
		t.Fatal(err)
	}
	if err := a.call("PUT", "settings", settings, nil); err != nil {
		t.Fatalf("saving with the new version: %v", err)
	}
	saved := settingsFile(t, data)
	kept(t, "saved", beforeFile, saved)
	var added []string
	for name := range saved {
		if _, ok := beforeFile[name]; !ok {
			added = append(added, name)
		}
	}
	t.Logf("schema version %v then %v; settings added: %v", beforeFile["schemaVersion"], saved["schemaVersion"], added)
	if _, err := os.Stat(filepath.Join(data, "config.json.bak")); err != nil {
		t.Errorf("no backup of the settings: %v", err)
	}
	for id, secret := range map[string]string{"obs-websocket": obsTestPassword, ids[0]: fakeKey} {
		if got, err := store.Get(id); err != nil || got != secret {
			t.Errorf("stored secret %s was not kept: %v", id, err)
		}
	}
	exitWithTray(t, "the new version")
}

func settingsFile(t *testing.T, dir string) map[string]any {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(content, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
