package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Exit in the tray must take the window with it, however soon after opening.
func TestExitClosesAWindowThatIsStillOpening(t *testing.T) {
	bin := nativeBinary(t)
	for _, after := range []time.Duration{0, 150 * time.Millisecond, 300 * time.Millisecond, 600 * time.Millisecond, time.Second, 2 * time.Second} {
		t.Run(fmt.Sprint(after), func(t *testing.T) {
			dir := scratchDir(t)
			a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: dir}
			writeConfig(t, dir, map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api,
				"interface": map[string]any{"setupDone": true, "notifications": false}})
			attachLog(t, dir)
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

// Issue #24: Exit chosen while a freshly opened window is still loading. Each
// attempt records whether the menu stayed open until the choice was made, which
// separates a lost choice from an application that did not stop.
func TestExitJustAfterTheWindowAppears(t *testing.T) {
	bin := nativeBinary(t)
	attempts, _ := strconv.Atoi(os.Getenv("LDC_UI_EXIT_ATTEMPTS"))
	if attempts == 0 {
		attempts = 5
	}
	var dismissed, stuck int
	for i := range attempts {
		after := time.Duration(i%10) * 150 * time.Millisecond
		dir := scratchDir(t)
		a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: dir}
		writeConfig(t, dir, map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api,
			"interface": map[string]any{"setupDone": true, "notifications": false}})
		attachLog(t, dir)
		engine := startProcess(t, nil, bin, "-config", filepath.Join(dir, "config.json"), "-no-hotkeys")
		pid := engine.cmd.Process.Pid
		var tray windows.HWND
		waitUntil(t, 15*time.Second, "the window", func() bool {
			tray = topWindow("LiveDelayControllerTray", false, pid)
			for _, child := range children(pid) {
				if windowOf(child, "") != 0 {
					return tray != 0
				}
			}
			return false
		})
		time.Sleep(after)

		menu := func() bool { return topWindow("#32768", true, pid) != 0 }
		postMessageW.Call(uintptr(tray), trayCallback, 0, wmRButtonUp)
		waitUntil(t, 10*time.Second, "the menu", menu)
		time.Sleep(300 * time.Millisecond) // as long as a person takes to aim
		open := menu()
		postMessageW.Call(uintptr(tray), wmKeyDown, vkUp, 0)
		time.Sleep(100 * time.Millisecond)
		postMessageW.Call(uintptr(tray), wmKeyDown, vkReturn, 0)
		chosen := time.Now()

		exited := func(limit time.Duration) bool {
			deadline := time.Now().Add(limit)
			for engine.running() || len(children(pid)) != 0 {
				if time.Now().After(deadline) {
					return false
				}
				time.Sleep(100 * time.Millisecond)
			}
			return true
		}
		if exited(20 * time.Second) {
			continue
		}
		// the application logs this before anything else it does about Exit, so
		// its absence means the choice never arrived
		data, _ := os.ReadFile(filepath.Join(dir, "logs", "ldc.log"))
		t.Logf("attempt %d (%v after the window): menu open at the choice=%v, exit reached the application=%v, engine running=%v, window processes=%d",
			i, after, open, strings.Contains(string(data), "exit requested"), engine.running(), len(children(pid)))
		t.Logf("attempt %d left after %v: %s", i, time.Since(chosen).Round(time.Second), describeChildren(pid))
		if !engine.running() {
			stuck++
			for _, child := range children(pid) {
				killProcess(child) // started by the engine of this test
			}
			continue
		}
		// the engine never stopped: choose again, as the person would
		chooseFromTray(t, tray, pid, vkUp, 1)
		if exited(20 * time.Second) {
			dismissed++
		} else {
			stuck++
		}
	}
	t.Logf("%d attempts: %d needed a second Exit, %d did not end", attempts, dismissed, stuck)
	if dismissed+stuck > 0 {
		t.Errorf("Exit did not end the application %d time(s)", dismissed+stuck)
	}
}
