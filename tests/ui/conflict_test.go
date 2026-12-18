package ui

// Issue #83: a form filled before a change made elsewhere must not undo it. The
// case that matters most is automatic start: restoring it puts the destinations
// on the air after a restart, without a click.

import (
	"testing"
	"time"
)

const conflictShown = "!document.querySelector('#conflict').hidden"

func settingsForm(b *browser) {
	b.click("#nav [data-page=settings]")
	b.until("the settings", "document.querySelector('#s-default').value !== ''")
	b.eval("loadSettings()", nil)
}

func turnAutoStartOff(t *testing.T, app *instance) {
	t.Helper()
	if err := app.call("PUT", "settings", map[string]any{"autoStartOutputs": false}, nil); err != nil {
		t.Fatal(err)
	}
}

func outputsRunning(t *testing.T, app *instance) bool {
	t.Helper()
	var status struct {
		OutputsRunning bool `json:"outputsRunning"`
	}
	if err := app.call("GET", "status", nil, &status); err != nil {
		t.Fatal(err)
	}
	return status.OutputsRunning
}

func TestStaleFormCannotTurnAutomaticStartBackOn(t *testing.T) {
	app, b := openInterface(t, nil) // automatic start is on by default
	destination := startSink(t)
	app.addPlatform("local", "rtmp://"+destination.address+"/live")

	settingsForm(b)
	b.fill("#s-vertical-address", "127.0.0.1:19996") // unsaved, unrelated
	b.click("#nav [data-page=overview]")
	b.click("#nav [data-page=settings]")
	turnAutoStartOff(t, app)
	b.click("#settings-form button[type=submit]")
	b.until("the refusal", conflictShown+" && !document.querySelector('#s-error').hidden")

	if settingsNow(t, app).AutoStartOutputs {
		t.Fatal("the stale form turned automatic start back on")
	}
	if !b.is("document.querySelector('#s-vertical-address').value === '127.0.0.1:19996' && !document.querySelector('#s-dirty').hidden") {
		t.Error("the unsaved edit was lost")
	}
	// nothing is sent again on its own
	time.Sleep(2500 * time.Millisecond)
	if settingsNow(t, app).AutoStartOutputs {
		t.Fatal("the rejected save was retried")
	}

	// after a restart, publishing alone sends nothing to the destination
	app.restart()
	app.publish()
	time.Sleep(8 * time.Second)
	if outputsRunning(t, app) || destination.count() != 0 || destination.media() != 0 {
		t.Fatalf("sent without being asked: running=%v sessions=%d media bytes=%d",
			outputsRunning(t, app), destination.count(), destination.media())
	}
	// and the destination does receive when asked, so the silence above means something
	if err := app.call("POST", "outputs/start", nil, nil); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 20*time.Second, "media at the destination", func() bool { return destination.media() > 100_000 })
}

// Automatic start the user left on keeps working.
func TestAutomaticStartStillWorksWhenEnabled(t *testing.T) {
	app := startApp(t, map[string]any{"autoStartOutputs": true})
	destination := startSink(t)
	app.addPlatform("local", "rtmp://"+destination.address+"/live")
	app.restart()
	app.publish()
	waitUntil(t, 30*time.Second, "media at the destination", func() bool { return destination.media() > 100_000 })
}

func TestReloadingAfterAConflictAllowsAnInformedSave(t *testing.T) {
	app, b := openInterface(t, nil)
	settingsForm(b)
	b.fill("#s-default", "77")
	turnAutoStartOff(t, app)
	b.click("#settings-form button[type=submit]")
	b.until("the refusal", conflictShown)

	b.click("#conflict-reload")
	b.until("the current values", "document.querySelector('#conflict').hidden && !document.querySelector('#s-autooutputs').checked && document.querySelector('#s-default').value !== '77'")
	settingsForm(b)
	b.fill("#s-default", "77")
	b.click("#settings-form button[type=submit]")
	b.until("the save", "document.querySelector('#s-dirty').hidden")
	if got := settingsNow(t, app); got.DefaultDelaySeconds != 77 || got.AutoStartOutputs {
		t.Fatalf("saved %d, automatic start %v", got.DefaultDelaySeconds, got.AutoStartOutputs)
	}
}

// Ordinary editing in one window never conflicts with itself: saving twice,
// after a command, and after changing the language and theme.
func TestOneWindowNeverConflictsWithItself(t *testing.T) {
	app, b := openInterface(t, nil)
	save := func(seconds string) {
		t.Helper()
		b.fill("#s-default", seconds)
		b.click("#settings-form button[type=submit]")
		b.until("the save of "+seconds, "document.querySelector('#s-dirty').hidden")
		if b.is(conflictShown) {
			t.Fatalf("saving %s was refused", seconds)
		}
	}
	settingsForm(b)
	save("41")
	save("42") // right after a successful save
	b.eval(`act("POST", "outputs/stop")`, nil)
	save("43")
	setLanguage(t, b, "en")
	b.fill("#s-theme", "light")
	save("44")

	b.click("#nav [data-page=delay]")
	b.until("the presets", "document.querySelector('#preset-rows input')")
	for _, step := range []string{"7", "9"} {
		b.fill("#preset-step", step)
		b.click("#presets-form button[type=submit]")
		b.until("the preset save", "document.querySelector('#preset-dirty').hidden")
	}
	b.click("#nav [data-page=chat]")
	b.until("the chat settings", "document.querySelector('#chat-font').value !== ''")
	for _, size := range []string{"16", "18"} {
		b.fill("#chat-font", size)
		b.until("the chat size "+size, "settings.chat.fontSize === "+size)
	}
	if b.is(conflictShown) {
		t.Fatal("the window conflicted with its own changes")
	}
	if got := settingsNow(t, app); got.DefaultDelaySeconds != 44 || got.AdjustStepSeconds != 9 || got.Chat.FontSize != 18 {
		t.Fatalf("saved %d, %d, %d", got.DefaultDelaySeconds, got.AdjustStepSeconds, got.Chat.FontSize)
	}
}

// Two windows edit the same values: the second to save is refused.
func TestSecondWindowCannotOverwriteTheFirst(t *testing.T) {
	app, first := openInterface(t, nil)
	second := startBrowser(t)
	second.open(app.url())
	second.until("the second window", "document.querySelector('#page-title').textContent")
	settingsForm(second)
	second.fill("#s-default", "55")

	settingsForm(first)
	first.fill("#s-default", "66")
	first.click("#settings-form button[type=submit]")
	first.until("the first save", "document.querySelector('#s-dirty').hidden")

	second.click("#settings-form button[type=submit]")
	second.until("the refusal", conflictShown)
	if got := settingsNow(t, app).DefaultDelaySeconds; got != 66 {
		t.Fatalf("default delay = %d, want the first window's 66", got)
	}
}

// The other forms that send back what they loaded refuse in the same way.
func TestOtherStaleFormsAreRefused(t *testing.T) {
	app, b := openInterface(t, nil)
	destination := startSink(t)
	app.addPlatform("local", "rtmp://"+destination.address+"/live")

	// presets
	b.click("#nav [data-page=delay]")
	b.until("the presets", "document.querySelector('#preset-rows input')")
	b.fill("#preset-step", "3")
	turnAutoStartOff(t, app)
	b.click("#presets-form button[type=submit]")
	b.until("the preset refusal", conflictShown)
	if got := settingsNow(t, app).AdjustStepSeconds; got == 3 {
		t.Error("the stale preset form was saved")
	}

	// a destination disabled elsewhere is not enabled again by an open dialog
	b.click("#nav [data-page=platforms]")
	b.until("the destination", "status && status.platforms.length === 1")
	b.eval("openPlatform(status.platforms[0])", nil)
	id := app.platformIDs()[0]
	if err := app.call("PUT", "platforms/"+id, map[string]any{"name": "local", "url": "rtmp://" + destination.address + "/live", "enabled": false}, nil); err != nil {
		t.Fatal(err)
	}
	b.click("#platform-form button[type=submit]")
	b.until("the dialog refusal", "!document.querySelector('#p-error').hidden")
	var list []struct{ Enabled bool }
	if err := app.call("GET", "platforms", nil, &list); err != nil {
		t.Fatal(err)
	}
	if list[0].Enabled {
		t.Error("the stale dialog enabled the destination again")
	}
}
