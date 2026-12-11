package ui

import (
	"testing"
	"time"
)

// Importing from the Settings page asks first, and says which destinations need
// their key again.
func TestImportSettingsFromThePage(t *testing.T) {
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})
	b := startBrowser(t)
	b.viewport(1180, 900, 1)
	b.open(app.url())
	b.until("the interface", "document.querySelector('#nav [data-page]')")
	b.click("#nav [data-page=settings]")

	// the file chooser cannot be driven; the page is handed the chosen file
	const choose = `(async () => {
		const backup = await request("GET", "backup");
		backup.settings.defaultDelaySeconds = 42;
		backup.platforms = [{id: "0123456789abcdef", name: "From the file", url: "rtmp://example.invalid/app", enabled: true}];
		const files = new DataTransfer();
		files.items.add(new File([JSON.stringify(backup)], "mine.json"));
		document.querySelector("#backup-file").files = files.files;
		document.querySelector("#backup-file").dispatchEvent(new Event("change"));
	})()`
	b.eval(choose, nil)
	b.click("#confirm-yes")
	b.until("the destinations to complete", "document.querySelector('#backup-result').textContent.includes('From the file')")
	waitUntil(t, 5*time.Second, "the imported delay", func() bool {
		var s struct{ DefaultDelaySeconds int }
		return app.call("GET", "settings", nil, &s) == nil && s.DefaultDelaySeconds == 42
	})
	var platforms []struct{ Enabled bool }
	if err := app.call("GET", "platforms", nil, &platforms); err != nil || len(platforms) != 1 || platforms[0].Enabled {
		t.Errorf("imported destinations: %+v %v", platforms, err)
	}
	var problems []string
	b.eval(auditScript, &problems)
	if len(problems) > 0 {
		t.Errorf("accessibility: %v", problems)
	}
}
