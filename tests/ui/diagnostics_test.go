package ui

import (
	"strings"
	"testing"
)

// The diagnostic page explains each check, and its report holds neither the key,
// the destination's name nor its server.
func TestDiagnosticPage(t *testing.T) {
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})
	app.addPlatform("Private channel name", "rtmp://private-server.invalid/app")
	ids := app.platformIDs()
	t.Cleanup(func() { removeCredentials(t, ids) })

	b := startBrowser(t)
	b.viewport(1180, 900, 1)
	b.open(app.url())
	b.until("the interface", "document.querySelector('#nav [data-page]')")
	b.click("#nav [data-page=diagnostics]")
	b.until("the checks", "document.querySelectorAll('#diag-list li').length >= 10")
	b.screenshot("diagnostics")
	// every message must exist: a missing one shows its key
	if b.is("/diag\\.[a-z]/.test(document.querySelector('#diag-list').textContent)") {
		var shown string
		b.eval("document.querySelector('#diag-list').textContent", &shown)
		t.Errorf("untranslated: %s", shown)
	}
	var report string
	b.eval("diagnosisReport", &report)
	for _, private := range []string{"Private channel", "private-server", fakeKey} {
		if strings.Contains(report, private) {
			t.Errorf("the report contains %q:\n%s", private, report)
		}
	}
	var problems []string
	b.eval(auditScript, &problems)
	if len(problems) > 0 {
		t.Errorf("accessibility: %v", problems)
	}
}
