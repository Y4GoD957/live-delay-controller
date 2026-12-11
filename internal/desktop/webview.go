package desktop

// WebViewDownload is Microsoft's own download page of the WebView2 runtime for
// people using an application that needs it.
const WebViewDownload = "https://developer.microsoft.com/microsoft-edge/webview2/consumer/"

// Answer is the reply to a question with three outcomes.
type Answer int

// The possible answers.
const (
	Cancel Answer = iota
	Yes
	No
)

// runtimeVersion returns the first value that names an installed runtime.
// Microsoft documents a missing, empty or 0.0.0.0 value as not installed.
func runtimeVersion(values ...string) string {
	for _, v := range values {
		if v != "" && v != "0.0.0.0" {
			return v
		}
	}
	return ""
}
