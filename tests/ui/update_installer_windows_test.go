package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An update is started by the application right before it closes. The installer
// must then wait for it, and still refuse to run over an application that stays.
// LDC_SETUP names the installer; it is installed into a temporary folder and
// removed again, so run it only where the application is not installed.
func TestInstallerWaitsForTheApplicationToClose(t *testing.T) {
	setup := os.Getenv("LDC_SETUP")
	if setup == "" {
		t.Skip("LDC_SETUP is not set")
	}
	bin := nativeBinary(t)
	app := startWithTray(t, bin, scratchDir(t), nil, "-no-hotkeys")
	dir := filepath.Join(t.TempDir(), "installed")
	silent := []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/NOICONS", "/DIR=" + dir}
	installed := filepath.Join(dir, "LiveDelayController.exe")

	refused := startProcess(t, nil, setup, silent...)
	waitUntil(t, time.Minute, "the installer to give up", func() bool { return !refused.running() })
	if _, err := os.Stat(installed); !os.IsNotExist(err) {
		t.Fatalf("installed over a running application: %v", err)
	}

	waiting := startProcess(t, nil, setup, append(silent, "/AFTEREXIT=yes")...)
	t.Cleanup(func() {
		uninstall := filepath.Join(dir, "unins000.exe")
		if _, err := os.Stat(uninstall); err != nil {
			return
		}
		p := startProcess(t, nil, uninstall, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART")
		waitUntil(t, time.Minute, "the removal", func() bool {
			_, err := os.Stat(installed)
			return !p.running() && os.IsNotExist(err)
		})
	})
	time.Sleep(4 * time.Second)
	if _, err := os.Stat(installed); !os.IsNotExist(err) || !waiting.running() {
		t.Fatalf("did not wait: running %v, %v", waiting.running(), err)
	}
	app.chooseExit()
	waitUntil(t, time.Minute, "the installation", func() bool {
		_, err := os.Stat(installed)
		return !waiting.running() && err == nil
	})
}
