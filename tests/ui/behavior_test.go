package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

type delayStatus struct {
	Protection       string
	RequestedSeconds float64
	AppliedSeconds   float64
}

func (a *instance) delay() delayStatus {
	a.t.Helper()
	var s struct{ Delay delayStatus }
	if err := a.call("GET", "status", nil, &s); err != nil {
		a.t.Fatal(err)
	}
	return s.Delay
}

// press sends one key the way the keyboard does, to whatever has the focus.
func (b *browser) press(key string, code int) {
	b.t.Helper()
	text := ""
	if key == "Enter" {
		text = "\r"
	}
	b.call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": key, "code": key, "windowsVirtualKeyCode": code, "text": text})
	b.call("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": key, "code": key, "windowsVirtualKeyCode": code})
}

func openInterface(t *testing.T, settings map[string]any) (*instance, *browser) {
	t.Helper()
	if settings == nil {
		settings = map[string]any{}
	}
	settings["interface"] = map[string]any{"setupDone": true}
	app := startApp(t, settings)
	b := startBrowser(t)
	b.viewport(1180, 780, 1)
	b.open(app.url())
	b.until("the interface", "document.querySelector('#page-title').textContent")
	t.Cleanup(func() {
		if len(b.errors) > 0 {
			t.Errorf("page errors: %s", strings.Join(b.errors, "\n"))
		}
	})
	return app, b
}

const (
	hero   = ".page:not([hidden]) [data-hero]"
	inPage = ".page:not([hidden]) "
	cancel = "#confirm-dialog button:not(#confirm-yes)"
)

func modeIs(mode string) string {
	return fmt.Sprintf("document.querySelector('%s').dataset.mode === '%s'", hero, mode)
}

func TestDestinationsCanBeManaged(t *testing.T) {
	app, b := openInterface(t, nil)
	destination := startSink(t)

	b.click("#nav [data-page=platforms]")
	b.until("the empty state", "!document.querySelector('#no-platforms').hidden")
	b.click("#add-platform")
	if !b.is("document.querySelector('#p-key').type === 'password'") {
		t.Error("the key is not masked")
	}
	b.fill("#p-name", "Local test server")
	b.fill("#p-url", "http://not-rtmp.example")
	b.fill("#p-key", fakeKey)
	b.click("#platform-form button[type=submit]")
	b.until("the validation message", "!document.querySelector('#p-error').hidden")
	if len(app.platformIDs()) != 0 {
		t.Fatal("an invalid destination was saved")
	}
	b.click("#p-reveal")
	if !b.is("document.querySelector('#p-key').type === 'text'") {
		t.Error("reveal did not show the key")
	}

	b.fill("#p-url", "rtmp://"+destination.address+"/live")
	b.click("#platform-form button[type=submit]")
	b.until("the card", "document.querySelectorAll('#platforms article').length === 1")
	if b.is("document.documentElement.outerHTML.includes('" + fakeKey + "') || [...document.querySelectorAll('input')].some(i => i.value === '" + fakeKey + "')") {
		t.Error("the key stayed in the page after saving")
	}
	if destination.count() != 0 {
		t.Error("configuring a destination started publishing")
	}

	b.click("#platforms article .row button:nth-child(3)")
	b.until("the edit form", "document.querySelector('#platform-dialog').open")
	b.fill("#p-name", "Renamed server")
	b.click("#platform-form button[type=submit]")
	b.until("the new name", "document.querySelector('#platforms h2').textContent === 'Renamed server'")
	var list []struct{ HasStreamKey bool }
	if err := app.call("GET", "platforms", nil, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || !list[0].HasStreamKey {
		t.Errorf("editing lost the key: %+v", list)
	}

	// going on air asks first, with Cancel focused, so Enter is safe
	b.click("#start-outputs")
	b.until("the confirmation", "document.querySelector('#confirm-dialog').open")
	b.press("Enter", 13)
	b.until("the dialog closed", "!document.querySelector('#confirm-dialog').open")
	if app.status().OutputsRunning {
		t.Fatal("Enter on the confirmation started the broadcast")
	}

	b.click("#platforms button.danger")
	b.click(cancel)
	if len(app.platformIDs()) != 1 {
		t.Fatal("cancel removed the destination")
	}
	b.click("#platforms button.danger")
	b.click("#confirm-yes")
	b.until("the empty state again", "!document.querySelector('#no-platforms').hidden")
}

func TestDelayAndProtectionFollowTheEngine(t *testing.T) {
	app, b := openInterface(t, map[string]any{"defaultDelaySeconds": 5, "protectionDelaySeconds": 8})
	b.until("no signal", modeIs("offline"))
	app.publish()
	b.until("live", modeIs("normal"))

	// a double click sends one command
	b.eval(`window.sent = 0; const real = window.fetch; window.fetch = (url, options) => {
		if (String(url).includes('delay/set')) window.sent++; return real(url, options) }`, nil)
	b.eval(`const preset = document.querySelector('.page:not([hidden]) [data-seconds="5"]'); preset.click(); preset.click()`, nil)
	b.until("delayed", modeIs("delayed"))
	var sent int
	b.eval("window.sent", &sent)
	if sent != 1 {
		t.Errorf("a double click sent %d commands", sent)
	}

	b.click(inPage + "[data-role=live]")
	b.until("live again", modeIs("normal"))

	b.click(inPage + "[data-role=protect]")
	// "protected" may only appear once the engine enforces it
	waitUntil(t, 40*time.Second, "protection", func() bool {
		shown := b.is(modeIs("protected"))
		d := app.delay()
		if shown && (d.Protection != "protected" || d.AppliedSeconds < d.RequestedSeconds-0.5) {
			t.Fatalf("the interface claimed protection while the engine said %+v", d)
		}
		return shown
	})

	// weakening protection asks first, and cancel keeps it
	b.click(inPage + "[data-role=live]")
	b.until("the confirmation", "document.querySelector('#confirm-dialog').open")
	b.click(cancel)
	b.click(inPage + "[data-role=protect]")
	b.press("Escape", 27)
	b.until("the dialog closed", "!document.querySelector('#confirm-dialog').open")
	if d := app.delay(); d.Protection != "protected" {
		t.Fatalf("cancel changed the protection: %+v", d)
	}
	b.click(inPage + "[data-role=protect]")
	b.click("#confirm-yes")
	b.until("protection off", modeIs("delayed"))
	// the confirmed answer belongs to this question only: the cancelled "return
	// to live" asked before must not receive it
	time.Sleep(time.Second)
	if d := app.delay(); d.RequestedSeconds != 8 {
		t.Errorf("a cancelled question was answered later: %+v", d)
	}
}

func TestSettingsLanguageAndThemePersist(t *testing.T) {
	app, b := openInterface(t, nil)

	// by keyboard: focus the menu entry and activate it
	b.eval("document.querySelector('#nav [data-page=settings]').focus()", nil)
	b.press("Enter", 13)
	b.until("the form", "document.querySelector('#s-presets').value")
	b.fill("#s-presets", "ten, twenty")
	b.click("#settings-form button[type=submit]")
	b.until("the validation message", "!document.querySelector('#s-error').hidden")

	// going elsewhere and back keeps the edit
	b.click("#nav [data-page=about]")
	b.click("#nav [data-page=settings]")
	if !b.is("document.querySelector('#s-presets').value === 'ten, twenty'") {
		t.Error("the unsaved edit was lost")
	}
	b.click("#s-discard")
	b.until("the form restored", "document.querySelector('#s-error').hidden && document.querySelector('#s-dirty').hidden")
	b.fill("#s-presets", "20, 10")
	b.fill("#s-language", "en")
	b.fill("#s-theme", "light")
	b.until("the unsaved mark", "!document.querySelector('#s-dirty').hidden")
	b.click("#settings-form button[type=submit]")
	b.until("english and light", "document.querySelector('#page-title').textContent === 'Settings' && document.documentElement.dataset.theme === 'light'")

	var saved struct {
		Presets   []int
		Interface struct{ Language, Theme string }
	}
	if err := app.call("GET", "settings", nil, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Interface.Language != "en" || saved.Interface.Theme != "light" || fmt.Sprint(saved.Presets) != "[10 20]" {
		t.Errorf("saved %+v", saved)
	}
	b.open("about:blank")
	b.open(app.url())
	b.until("the choices after reopening", "document.documentElement.lang === 'en' && document.documentElement.dataset.theme === 'light'")

	// the match-Windows theme follows the system; the page reopens where it was
	b.until("the form", "document.querySelector('#s-presets').value")
	b.fill("#s-theme", "system")
	b.click("#settings-form button[type=submit]")
	for _, scheme := range []string{"dark", "light"} {
		b.call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": scheme}}})
		b.until("the "+scheme+" system theme", "document.documentElement.dataset.theme === '"+scheme+"'")
	}
}

func TestHotkeysAndTransitionScreen(t *testing.T) {
	app, b := openInterface(t, nil)

	b.click("#nav [data-page=hotkeys]")
	b.until("the shortcuts", "document.querySelector('#hotkey-rows .keys')")
	press := func(row int, key string) {
		b.eval(fmt.Sprintf(`document.querySelectorAll('#hotkey-rows .keys')[%d].dispatchEvent(
			new KeyboardEvent('keydown', {code: '%s', ctrlKey: true, shiftKey: true, bubbles: true}))`, row, key), nil)
	}
	press(0, "F2")
	press(1, "F2")
	b.until("the conflict", "!document.querySelector('#hotkey-conflict').hidden && document.querySelector('#hotkey-save').disabled")
	press(1, "F3")
	b.click("#hotkey-save")
	waitUntil(t, 10*time.Second, "the saved shortcut", func() bool {
		var s struct{ Hotkeys []struct{ Keys string } }
		if err := app.call("GET", "settings", nil, &s); err != nil {
			t.Fatal(err)
		}
		return len(s.Hotkeys) > 1 && s.Hotkeys[0].Keys == "Ctrl+Shift+F2" && s.Hotkeys[1].Keys == "Ctrl+Shift+F3"
	})

	b.click("#nav [data-page=transition]")
	b.until("the preview", "document.querySelector('#t-image').src.startsWith('blob:')")
	var before string
	b.eval("document.querySelector('#t-image').src", &before)
	b.fill("#t-text", "Back soon")
	b.until("a new preview", "document.querySelector('#t-image').src !== '"+before+"'")
	b.fill("#t-background", `C:\does\not\exist.png`)
	b.until("the missing file message", "!document.querySelector('#t-problem').hidden")
}

// With the engine gone the interface must not keep showing the last state.
func TestUnreachableEngineIsReportedAsUnknown(t *testing.T) {
	app, b := openInterface(t, nil)
	b.until("a state", modeIs("offline"))
	app.kill()
	b.until("unknown state", modeIs("unknown"))
	b.until("disabled controls", "[...document.querySelectorAll('.page:not([hidden]) [data-controls] button')].every(e => e.disabled)")
	b.errors = nil // failed requests are expected here
}

// Problems are announced on every page, once, and lead to the logs.
func TestNotificationsReportProblems(t *testing.T) {
	app, b := openInterface(t, nil)
	b.until("no button without problems", "document.querySelector('#alerts').hidden")
	app.addPlatform("Unreachable destination", "rtmp://127.0.0.1:1/live")
	app.publish()
	b.click("#nav [data-page=about]")
	b.until("the new notification", "!document.querySelector('#alerts').hidden && document.querySelector('#alerts-count').textContent === '1'")
	b.click("#alerts")
	b.until("the list", "document.querySelector('#alerts-panel').matches(':popover-open') && document.querySelector('#alerts-list').textContent.includes('Unreachable destination')")
	b.press("Escape", 27)
	b.until("the list closed", "!document.querySelector('#alerts-panel').matches(':popover-open')")
	// the same destination keeps failing, which is not news again
	time.Sleep(8 * time.Second)
	if !b.is("document.querySelector('#alerts-count').textContent === ''") {
		t.Error("an ongoing problem was announced again")
	}
	b.click("#alerts")
	b.click("#alerts-all")
	b.until("the logs", "document.querySelector('#page-title').textContent === 'Registros'")
}

// Every control can be reached with Tab alone, and shows where the focus is.
func TestKeyboardReachesEveryControl(t *testing.T) {
	app, b := openInterface(t, nil)
	app.addPlatform("Local test server", "rtmp://127.0.0.1:1/live")

	var pages []string
	b.eval("[...document.querySelectorAll('#nav [data-page]')].map(e => e.dataset.page)", &pages)
	for _, page := range pages {
		b.click("#nav [data-page=" + page + "]")
		time.Sleep(700 * time.Millisecond)
		var wanted int
		b.eval(`(() => {
			const list = [...document.querySelectorAll('button, input, select, textarea, summary, [tabindex]')].filter(
				(e) => e.checkVisibility({ visibilityProperty: true }) && !e.matches(':disabled, [tabindex="-1"]'));
			list.forEach((e, i) => (e.dataset.tab = i));
			document.activeElement.blur();
			window.reached = new Set(); window.invisibleFocus = new Set();
			return list.length;
		})()`, &wanted)
		if wanted < 5 {
			t.Fatalf("%s: only %d controls found, so nothing was checked", page, wanted)
		}
		for range wanted + 15 {
			b.press("Tab", 9)
			b.eval(`(() => {
				const e = document.activeElement;
				if (!e || e === document.body) return;
				if (e.dataset.tab !== undefined) window.reached.add(e.dataset.tab);
				const style = getComputedStyle(e);
				if (style.outlineStyle === 'none' && style.boxShadow === 'none') window.invisibleFocus.add(e.tagName + '#' + e.id);
			})()`, nil)
		}
		var missed, unmarked []string
		b.eval(`[...document.querySelectorAll('[data-tab]')].filter((e) => !window.reached.has(e.dataset.tab) && e.isConnected && e.checkVisibility())
			.map((e) => e.tagName + '#' + e.id + ' ' + e.textContent.trim().slice(0, 30))`, &missed)
		b.eval("[...window.invisibleFocus]", &unmarked)
		if len(missed) > 0 {
			t.Errorf("%s: not reachable with Tab: %q", page, missed)
		}
		if len(unmarked) > 0 {
			t.Errorf("%s: focus not visible on %q", page, unmarked)
		}
		b.eval("document.querySelectorAll('[data-tab]').forEach((e) => delete e.dataset.tab)", nil)
	}
}
