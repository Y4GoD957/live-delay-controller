package ui

import (
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// debugPort returns the environment that makes the application's window listen
// for DevTools on port. An elevated process, which every process on a hosted
// runner is, ignores the variable, so there the WebView2 policy is set instead.
// LDC_UI_WEBVIEW_POLICY must never be set on a computer somebody uses: it
// writes to the machine policy.
func debugPort(t *testing.T, port string) []string {
	t.Helper()
	args := "--remote-debugging-port=" + port
	if os.Getenv("LDC_UI_WEBVIEW_POLICY") != "" {
		const path = `SOFTWARE\Policies\Microsoft\Edge\WebView2\AdditionalBrowserArguments`
		k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, path, registry.SET_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		if err := k.SetStringValue("LiveDelayController.exe", args); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.SET_VALUE); err == nil {
				_ = k.DeleteValue("LiveDelayController.exe")
				k.Close()
			}
		})
	}
	return []string{"WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=" + args}
}
