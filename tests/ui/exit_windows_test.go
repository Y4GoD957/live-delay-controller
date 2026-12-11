package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Exit in the tray must take the window with it, however soon after opening.
func TestExitClosesAWindowThatIsStillOpening(t *testing.T) {
	bin := nativeBinary(t)
	for _, after := range []time.Duration{0, 150 * time.Millisecond, 300 * time.Millisecond, 600 * time.Millisecond, time.Second, 2 * time.Second} {
		t.Run(fmt.Sprint(after), func(t *testing.T) {
			dir := t.TempDir()
			a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: dir}
			writeConfig(t, dir, map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api,
				"interface": map[string]any{"setupDone": true, "notifications": false}})
			engine := startProcess(t, nil, bin, "-config", filepath.Join(dir, "config.json"), "-no-hotkeys")
			var tray windows.HWND
			waitUntil(t, 15*time.Second, "the tray", func() bool {
				tray = topWindow("LiveDelayControllerTray", false, engine.cmd.Process.Pid)
				return tray != 0
			})
			time.Sleep(after)
			chooseFromTray(t, tray, engine.cmd.Process.Pid, vkUp, 1)
			waitUntil(t, 15*time.Second, "the engine to exit", func() bool { return !engine.running() })

			left := func() []int { return children(engine.cmd.Process.Pid) }
			defer func() {
				for _, pid := range left() {
					killProcess(pid) // a child of the engine this test started
				}
				time.Sleep(time.Second)
			}()
			deadline := time.Now().Add(15 * time.Second)
			for len(left()) != 0 && time.Now().Before(deadline) {
				time.Sleep(200 * time.Millisecond)
			}
			if pids := left(); len(pids) != 0 {
				t.Errorf("%d processes started by the engine are still running", len(pids))
			}
		})
	}
}

func killProcess(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
		_ = p.Release()
	}
}
