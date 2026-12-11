package desktop

import (
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	webViewClient = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

	mbYesNoCancel = 0x3
	idNo          = 7
)

// SystemVersion names the version of Windows, for diagnostics.
func SystemVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("Windows %d.%d build %d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

// WebViewVersion returns the version of the installed WebView2 runtime, or "".
func WebViewVersion() string {
	read := func(root registry.Key, path string) string {
		k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
		if err != nil {
			return ""
		}
		defer k.Close()
		version, _, err := k.GetStringValue("pv")
		if err != nil {
			return ""
		}
		return version
	}
	return runtimeVersion(
		read(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\`+webViewClient),
		read(registry.LOCAL_MACHINE, `SOFTWARE\`+webViewClient),
		read(registry.CURRENT_USER, `Software\`+webViewClient))
}

// Choose asks a question that can be answered yes, no or cancel.
func Choose(title, text string) Answer {
	switch messageBox(title, text, mbYesNoCancel|mbIconWarning|mbTopmost) {
	case idYes:
		return Yes
	case idNo:
		return No
	}
	return Cancel
}
