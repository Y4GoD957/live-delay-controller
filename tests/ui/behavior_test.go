package ui

import (
	"fmt"
	"net/http"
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
	b.until("the form", "document.querySelector('#s-default').value")
	b.fill("#s-default", "0")
	b.click("#settings-form button[type=submit]")
	if !b.is("!document.querySelector('#s-default').checkValidity()") {
		t.Error("a delay of zero was accepted")
	}

	// going elsewhere and back keeps the edit
	b.click("#nav [data-page=about]")
	b.click("#nav [data-page=settings]")
	if !b.is("document.querySelector('#s-default').value === '0'") {
		t.Error("the unsaved edit was lost")
	}
	b.click("#s-discard")
	b.until("the form restored", "document.querySelector('#s-default').value !== '0' && document.querySelector('#s-dirty').hidden")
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
	if saved.Interface.Language != "en" || saved.Interface.Theme != "light" || fmt.Sprint(saved.Presets) != "[5 10 15 30 60 120 180 300]" {
		t.Errorf("saved %+v", saved)
	}
	b.open("about:blank")
	b.open(app.url())
	b.until("the choices after reopening", "document.documentElement.lang === 'en' && document.documentElement.dataset.theme === 'light'")

	// the match-Windows theme follows the system; the page reopens where it was
	b.until("the form", "document.querySelector('#s-default').value")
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
				(e) => e.checkVisibility({ visibilityProperty: true }) && !e.matches(':disabled, [tabindex="-1"]') && !e.closest('[inert]'));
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

// The editor offers what the engine's catalog offers, asks for confirmation only
// where the catalog marks a risk, and without the catalog keeps the saved
// shortcuts visible but locked, with an error, instead of a list of its own.
func TestHotkeyEditorUsesTheEngineCatalog(t *testing.T) {
	_, b := openInterface(t, nil)
	b.click("#nav [data-page=hotkeys]")
	b.until("the shortcuts", "document.querySelector('#hotkey-rows .keys')")

	var offered []string
	b.eval(`[...document.querySelector('#hotkey-rows select').options].map(o => o.value)`, &offered)
	var catalog struct {
		Commands []struct {
			Risk      string
			Shortcuts []struct{ Action string }
		}
	}
	b.eval(`request("GET", "commands")`, &catalog)
	want := map[string]bool{}
	for _, c := range catalog.Commands {
		for _, s := range c.Shortcuts {
			want[s.Action] = true
		}
	}
	if len(offered) != len(want) {
		t.Fatalf("the editor offers %v, the catalog %v", offered, want)
	}
	for _, o := range offered {
		if !want[o] {
			t.Errorf("%s is offered but not in the catalog", o)
		}
	}

	// confirmation follows the catalog's risk, and does not survive a change of action
	row := "document.querySelector('#hotkey-rows .hotkey')"
	set := func(action string) {
		b.eval(fmt.Sprintf(`(() => { const s = %s.querySelector('select'); s.value = '%s'; s.dispatchEvent(new Event('change')); })()`, row, action), nil)
	}
	boxes := row + ".querySelectorAll('input[type=checkbox]')" // active, confirmed
	confirmShown := func() bool { return b.is("!" + boxes + "[1].closest('label').hidden") }
	set("protectOff")
	if !confirmShown() {
		t.Error("removing protection does not ask for confirmation")
	}
	b.eval(boxes+"[1].click()", nil)
	if !b.is(boxes + "[1].checked") {
		t.Fatal("the confirmation could not be given")
	}
	set("openWindow")
	if b.is(boxes + "[1].checked") {
		t.Error("a confirmation carried over to another action")
	}
	if confirmShown() {
		t.Error("a window action asks for protection confirmation")
	}
	set("disable")
	if !confirmShown() {
		t.Error("return to live does not ask for confirmation")
	}

	// without the catalog the saved shortcuts stay, editing is off, and the error says why
	b.eval(`(() => { const real = window.request; window.request = async (m, p, body) => {
		if (p === "commands") throw new Error("down");
		return real(m, p, body);
	}; return loadHotkeys(); })()`, nil)
	b.until("the error", "!document.querySelector('#hotkey-catalog-error').hidden")
	for _, check := range []string{
		"document.querySelectorAll('#hotkey-rows .hotkey').length > 0",
		"document.querySelector('#hotkey-rows select').disabled",
		"document.querySelector('#hotkey-save').disabled",
		"document.querySelector('#hotkey-add').disabled",
		"document.querySelector('#hotkey-defaults').disabled",
	} {
		if !b.is(check) {
			t.Errorf("without the catalog, expected: %s", check)
		}
	}
	if b.is("document.querySelector('#hotkey-rows select').options.length > 1") {
		t.Error("an action list was offered without the catalog")
	}
}

// Authorizing, replacing and revoking an integration from the settings screen:
// the token is shown once, works until replaced or revoked, and a sensitive
// permission is never ticked by default.
func TestIntegrationsScreen(t *testing.T) {
	app, b := openInterface(t, nil)
	b.click("#nav [data-page=settings]")
	b.until("the integrations card", "document.querySelector('#integration-add')")
	b.click("#integration-add")
	b.until("the dialog", "document.querySelector('#integration-dialog').open")
	if b.is("document.querySelector('#integration-scopes input[value=sensitive]').checked") {
		t.Fatal("the sensitive permission is ticked by default")
	}
	b.eval(`(() => { const s = document.querySelector('#integration-scopes input[value=sensitive]'); s.click(); })()`, nil)
	b.until("the warning", "!document.querySelector('#integration-warn').hidden")
	b.eval(`document.querySelector('#integration-scopes input[value=sensitive]').click()`, nil)
	b.fill("#integration-name", "Desk deck")
	b.eval(`document.querySelector('#integration-scopes input[value=delay]').click()`, nil)
	b.eval(`document.querySelector('#integration-form').requestSubmit()`, nil)
	b.until("the review", "document.querySelector('#confirm-dialog').open")
	b.click("#confirm-yes")
	b.until("the credential", "document.querySelector('#credential-dialog').open && document.querySelector('#credential-value').value.length > 20")
	var token string
	b.eval("document.querySelector('#credential-value').value", &token)

	// the credential works, with the scopes chosen, and is listed without its token
	call := func(tok, path string) int {
		req, _ := http.NewRequest("GET", "http://"+app.api+"/api/"+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := call(token, "status"); code != http.StatusOK {
		t.Fatalf("read with the new credential: %d", code)
	}
	b.click("#credential-close")
	b.until("the row", "document.querySelector('#integrations-list li')")
	if b.is("document.body.innerHTML.includes('" + token + "')") {
		t.Error("the token is still on the page after it was shown")
	}
	b.until("the state", "document.querySelector('#integrations-list li').textContent.includes('Desk deck')")

	// replacing it ends the old token and shows a new one
	b.eval(`[...document.querySelectorAll('#integrations-list button')].find(x => !x.classList.contains('danger')).click()`, nil)
	b.until("the question", "document.querySelector('#confirm-dialog').open")
	b.click("#confirm-yes")
	b.until("the new credential", "document.querySelector('#credential-dialog').open && document.querySelector('#credential-value').value.length > 20")
	var next string
	b.eval("document.querySelector('#credential-value').value", &next)
	b.click("#credential-close")
	if next == token || call(token, "status") != http.StatusUnauthorized || call(next, "status") != http.StatusOK {
		t.Fatal("replacing the credential did not switch tokens")
	}

	// revoking it ends it
	b.eval(`document.querySelector('#integrations-list button.danger').click()`, nil)
	b.until("the question", "document.querySelector('#confirm-dialog').open")
	b.click("#confirm-yes")
	b.until("an empty list", "document.querySelectorAll('#integrations-list li').length === 0")
	if call(next, "status") != http.StatusUnauthorized {
		t.Fatal("a revoked credential still works")
	}
}
