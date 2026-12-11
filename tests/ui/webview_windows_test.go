package ui

import (
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Without a usable WebView2 runtime the window process explains it and waits for
// a choice. The runtime is hidden with the variable of Microsoft's own loader.
// Only cancel is answered: the other answers open a browser.
func TestMissingWebViewIsExplained(t *testing.T) {
	bin := nativeBinary(t)
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})
	window := startProcess(t, []string{"WEBVIEW2_BROWSER_EXECUTABLE_FOLDER=" + t.TempDir()},
		bin, "ui", "-config", filepath.Join(app.dir, "config.json"))

	var question windows.HWND
	waitUntil(t, 20*time.Second, "the explanation", func() bool {
		question = windowOf(window.cmd.Process.Pid, "#32770")
		return question != 0
	})
	postMessageW.Call(uintptr(question), wmCommand, idCancel, 0)
	waitUntil(t, 10*time.Second, "the window process to end", func() bool { return !window.running() })
	if code := window.cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("exit code %d", code)
	}
	if err := app.call("GET", "health", nil, nil); err != nil {
		t.Errorf("the engine stopped: %v", err)
	}
}
