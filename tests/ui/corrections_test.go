package ui

// Regression tests for defects found in the practical validation of alpha.6.

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

const profileOptions = "[...document.querySelector('#profile-select').options].map(o => o.textContent).join(',')"

func setLanguage(t *testing.T, b *browser, language string) {
	t.Helper()
	b.click("#nav [data-page=settings]")
	// the page loads the settings as it opens, which would undo a change made
	// before that ends
	b.eval("loadSettings()", nil)
	b.fill("#s-language", language)
	b.click("#settings-form button[type=submit]")
	b.until("the language", "document.documentElement.lang === '"+language+"' && document.querySelector('#s-dirty').hidden")
}

func TestTheBuiltInProfileIsNamedInTheLanguage(t *testing.T) {
	app, b := openInterface(t, nil)
	options := func(want string) {
		t.Helper()
		b.click("#nav [data-page=hotkeys]")
		b.until("profiles "+want, profileOptions+" === '"+want+"'")
	}
	options("Padrão")
	setLanguage(t, b, "en")
	options("Default")
	setLanguage(t, b, "pt-BR")
	options("Padrão")

	// a name the user chose is left as typed, even this one
	for _, body := range []map[string]any{
		{"action": "rename", "id": "default", "name": "Default"},
		{"action": "create", "name": "Jogo"},
	} {
		if err := app.call("POST", "hotkeys/profiles", body, nil); err != nil {
			t.Fatal(err)
		}
	}
	b.open("about:blank")
	b.open(app.url())
	options("Default,Jogo")
}

func TestSavingSettingsKeepsTheDelayButtons(t *testing.T) {
	app, b := openInterface(t, nil)
	list := []map[string]any{{"id": "a", "name": "", "seconds": 10}, {"id": "b", "name": "Curto", "seconds": 5},
		{"id": "c", "name": "Curto 2", "seconds": 5}, {"id": "d", "name": "Ranqueada", "seconds": 30}}
	if err := app.call("PUT", "settings", map[string]any{"presetList": list, "presets": []int{5, 10, 30}}, nil); err != nil {
		t.Fatal(err)
	}
	want := settingsNow(t, app).PresetList
	b.open("about:blank")
	b.open(app.url())
	for range 2 {
		setLanguage(t, b, "en")
		setLanguage(t, b, "pt-BR")
	}
	if got := settingsNow(t, app).PresetList; !slices.Equal(got, want) {
		t.Fatalf("presets after saving settings: %+v, want %+v", got, want)
	}
	// the settings page leads to the one place they are edited
	b.click("#settings-form [data-open=delay]")
	b.until("the editor", "document.querySelectorAll('#preset-rows .preset-row').length === 4")
}

// No button may cover another or cut its name, so a click only ever chooses the
// delay it shows.
func TestDelayButtonsNeverOverlap(t *testing.T) {
	app, b := openInterface(t, nil)
	var list []map[string]any
	var delays []int
	for i := range 12 {
		name, delay := "", 5*(i+1)
		switch i % 4 {
		case 1:
			name = fmt.Sprintf("Ranqueada %d", i)
		case 2:
			name = fmt.Sprintf("Um nome comprido de quarenta letras %4d", i)
		case 3:
			name = fmt.Sprintf("SemEspaçosNenhumNomeMuitoComprido%07d", i)
		}
		list = append(list, map[string]any{"id": fmt.Sprintf("p%d", i), "name": name, "seconds": delay})
		delays = append(delays, delay)
	}
	if err := app.call("PUT", "settings", map[string]any{"presetList": list, "presets": delays}, nil); err != nil {
		t.Fatal(err)
	}
	const problems = `(() => {
		const all = [...document.querySelectorAll('.page:not([hidden]) [data-role=presets] button')];
		const out = [];
		if (all.length !== 12) out.push('buttons: ' + all.length);
		for (const [i, a] of all.entries()) {
			const r = a.getBoundingClientRect();
			if (a.scrollWidth > a.clientWidth + 1) out.push('cut: ' + a.textContent);
			if (r.left < 0 || r.right > innerWidth + 1) out.push('outside: ' + a.textContent);
			for (const b of all.slice(i + 1)) {
				const s = b.getBoundingClientRect();
				if (r.left < s.right - 1 && s.left < r.right - 1 && r.top < s.bottom - 1 && s.top < r.bottom - 1) out.push('overlap: ' + a.textContent + ' / ' + b.textContent);
			}
			a.scrollIntoView({block: 'center'});
			const q = a.getBoundingClientRect();
			for (const x of [q.left + 3, q.left + q.width / 2, q.right - 3])
				if (document.elementFromPoint(x, q.top + q.height / 2) !== a) out.push('covered: ' + a.textContent);
		}
		return out.join('; ');
	})()`
	b.open("about:blank")
	b.open(app.url())
	b.until("the buttons", "document.querySelectorAll('.page:not([hidden]) [data-role=presets] button').length === 12")
	for _, page := range []string{"overview", "compact"} {
		if page == "compact" {
			b.click("#compact")
		}
		for _, size := range []struct {
			width, height int
			scale         float64
		}{{400, 600, 1}, {400, 600, 2}, {320, 480, 1}, {1180, 780, 1}} {
			b.viewport(size.width, size.height, size.scale)
			b.until("the buttons", "document.querySelectorAll('.page:not([hidden]) [data-role=presets] button').length === 12")
			time.Sleep(500 * time.Millisecond) // the sidebar narrows with a transition
			var got string
			b.eval(problems, &got)
			if got != "" {
				t.Errorf("%s %dx%d at %v: %s", page, size.width, size.height, size.scale, got)
			}
		}
	}
	b.viewport(400, 600, 1)
	b.screenshot("compact-presets")
}

// ratio is the contrast between the text of an element and what is behind it.
const ratio = `((selector) => {
	const rgb = (c) => c.match(/[\d.]+/g).map(Number);
	const light = (c) => rgb(c).slice(0, 3).map((v) => v / 255).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
		.reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0);
	const node = document.querySelector(selector);
	let behind = node;
	while (behind.parentElement && (rgb(getComputedStyle(behind).backgroundColor)[3] === 0)) behind = behind.parentElement;
	const [high, low] = [light(getComputedStyle(node).color), light(getComputedStyle(behind).backgroundColor)].sort((a, b) => b - a);
	return (high + 0.05) / (low + 0.05);
})`

func TestAnUnreadableThemeCanBeUndone(t *testing.T) {
	app, b := openInterface(t, nil)
	b.click("#nav [data-page=appearance]")
	b.click("#theme-new")
	b.until("the name dialog", "document.querySelector('#name-dialog').open")
	b.fill("#name-value", "Escuro demais")
	b.eval(submitName, nil)
	b.until("an editable theme", "!document.querySelector('#theme-actions').hidden")

	// every color the same: the worst a theme can do
	b.eval(`document.querySelectorAll('#theme-colors input[type=text]').forEach((hex) => { hex.value = '#2a1f4a'; hex.dispatchEvent(new Event('input')); })`, nil)
	for _, scheme := range []string{"#theme-cancel", "#theme-reset", "#theme-save", "#theme-select", "#theme-contrast li"} {
		var got float64
		b.eval(ratio+"('"+scheme+"')", &got)
		if got < 3 {
			t.Errorf("%s has contrast %.2f during the preview", scheme, got)
		}
	}
	b.click("#theme-save")
	b.until("the refusal", "!document.querySelector('#theme-error').hidden")
	if colors := settingsNow(t, app).Themes[0].Colors; len(colors) != 0 {
		t.Fatalf("saved an unreadable theme: %v", colors)
	}
	b.click("#theme-cancel")
	b.until("the previous colors", "document.documentElement.style.getPropertyValue('--text') === ''")

	// one already saved that way, by hand or by an earlier version, is not applied
	theme := settingsNow(t, app).Themes[0]
	if err := app.call("PUT", "settings", map[string]any{"themes": []map[string]any{
		{"id": theme.ID, "name": theme.Name, "base": "dark", "colors": map[string]string{"text": "#101218", "surface": "#101218", "sidebar": "#101218"}},
	}, "activeTheme": theme.ID}, nil); err != nil {
		t.Fatal(err)
	}
	b.open("about:blank")
	b.open(app.url())
	b.until("the built-in colors", "document.querySelector('#page-title').textContent && document.documentElement.style.getPropertyValue('--text') === ''")

	// a readable customization is still applied
	if err := app.call("PUT", "settings", map[string]any{"themes": []map[string]any{
		{"id": theme.ID, "name": theme.Name, "base": "dark", "colors": map[string]string{"accent": "#aa3311"}},
	}, "activeTheme": theme.ID}, nil); err != nil {
		t.Fatal(err)
	}
	b.open("about:blank")
	b.open(app.url())
	b.until("the custom accent", "document.documentElement.style.getPropertyValue('--accent') === '#aa3311'")
}

// After a change of language nothing on any page, read aloud or shown, may stay
// in the previous one.
func TestNamesFollowTheLanguage(t *testing.T) {
	_, b := openInterface(t, nil)
	const pages = "[...document.querySelectorAll('#nav [data-page]')].map(n => n.dataset.page)"
	var names []string
	b.eval(pages, &names)
	for _, change := range []struct{ from, to string }{{"0", "en"}, {"1", "pt-BR"}} {
		setLanguage(t, b, change.to)
		for _, page := range names {
			b.click("#nav [data-page=" + page + "]")
			// hidden elements are not read aloud and are redrawn when shown
			check := fmt.Sprintf(`(() => {
				const old = %s, now = 1 - old;
				const texts = new Set(Object.values(MESSAGES).filter((m) => m[old] !== m[now]).map((m) => m[old]));
				for (const m of Object.values(MESSAGES)) texts.delete(m[now]);
				const out = [];
				for (const node of document.querySelectorAll('body *'))
					if (node.getClientRects().length)
						for (const name of ['aria-label', 'title', 'placeholder', 'alt'])
							if (texts.has(node.getAttribute(name))) out.push(name + '=' + node.getAttribute(name));
				return out.join('; ');
			})()`, change.from)
			var stale string
			for range 20 {
				b.eval(check, &stale)
				if stale == "" {
					break
				}
				time.Sleep(250 * time.Millisecond)
			}
			if stale != "" {
				t.Errorf("%s after changing to %s: %s", page, change.to, stale)
			}
		}
	}
}

func TestShortcutRowsStayTogether(t *testing.T) {
	_, b := openInterface(t, nil)
	b.click("#nav [data-page=hotkeys]")
	b.until("the rows", "document.querySelector('#hotkey-rows .keys')")
	// the delete button stays on the first line of its row, and nothing spills out
	const problems = `(() => [...document.querySelectorAll('#hotkey-rows .hotkey')].flatMap((row, i) => {
		const keys = row.querySelector('.keys').getBoundingClientRect();
		const remove = row.lastElementChild.getBoundingClientRect();
		const out = [];
		if (innerWidth > 1100 && Math.abs((keys.top + keys.bottom) / 2 - (remove.top + remove.bottom) / 2) > 8) out.push(i + ': delete button on another line');
		if (row.scrollWidth > row.clientWidth + 1) out.push(i + ': wider than the card');
		return out;
	}).join('; '))()`
	check := func(language string) {
		t.Helper()
		for _, size := range []struct {
			width int
			scale float64
		}{{1500, 1}, {1180, 1}, {1180, 1.5}, {1000, 1}, {700, 1}} {
			b.viewport(size.width, 780, size.scale)
			var got string
			b.eval(problems, &got)
			if got != "" {
				t.Errorf("%s %d at %v: %s", language, size.width, size.scale, got)
			}
		}
		b.viewport(1180, 780, 1)
		b.screenshot("hotkeys-" + language)
	}
	check("pt")
	setLanguage(t, b, "en")
	b.click("#nav [data-page=hotkeys]")
	b.until("the rows", "document.querySelector('#hotkey-rows .keys')")
	check("en")
}

// Recording a combination another shortcut already uses must warn about it. The
// engine's answer is simulated: the test application registers no global keys.
func TestRecordingAUsedCombinationWarns(t *testing.T) {
	_, b := openInterface(t, nil)
	b.click("#nav [data-page=hotkeys]")
	b.until("the rows", "document.querySelector('#hotkey-rows .keys')")
	b.eval(`(() => {
		const real = request;
		request = (method, path, body) => path === "hotkeys/capture" && body.capturing
			? real(method, path, body).then(() => ({ pressed: "Ctrl+Alt+F6" })) : real(method, path, body);
	})()`, nil)
	b.call("Emulation.setFocusEmulationEnabled", map[string]any{"enabled": true})
	b.eval("document.querySelectorAll('#hotkey-rows .keys')[1].focus()", nil)
	b.until("the warning", "!document.querySelector('#hotkey-conflict').hidden && document.querySelector('#hotkey-save').disabled")
}

// BUG-02: the configured step is what the step buttons add and subtract, as it
// is for the commands.
func TestStepButtonsFollowTheConfiguredStep(t *testing.T) {
	app, b := openInterface(t, map[string]any{"adjustStepSeconds": 7})
	if err := app.call("POST", "delay/set", map[string]int{"seconds": 40}, nil); err != nil {
		t.Fatal(err)
	}
	raise := "(document.querySelector('.page:not([hidden]) [data-role=raise]') || {}).textContent"
	b.until("the next step up", raise+" && "+raise+".includes('47')")
	if !b.is("(document.querySelector('.page:not([hidden]) [data-role=lower]') || {}).textContent.includes('33')") {
		t.Error("the button below does not show one step down")
	}
	b.click(".page:not([hidden]) [data-role=raise]")
	b.until("47 s requested", "status && Math.round(status.delay.requestedSeconds) === 47")
}

// BUG-13: settings changed by a script or an integration reach the open window.
func TestSettingsChangedOutsideTheWindowAppear(t *testing.T) {
	app, b := openInterface(t, nil)
	var settings map[string]any
	if err := app.call("GET", "settings", nil, &settings); err != nil {
		t.Fatal(err)
	}
	settings["interface"].(map[string]any)["theme"] = "light"
	settings["interface"].(map[string]any)["language"] = "en"
	if err := app.call("PUT", "settings", settings, nil); err != nil {
		t.Fatal(err)
	}
	b.until("the new theme and language", "document.documentElement.dataset.theme === 'light' && document.documentElement.lang === 'en'")
}

// BUG-13 must not mistake the window's own save for a change made elsewhere: the
// notice would appear after every save and the page could be redrawn under the
// person editing it.
func TestSavingSettingsIsNotAChangeMadeElsewhere(t *testing.T) {
	_, b := openInterface(t, nil)
	b.click("#nav [data-page=settings]")
	b.eval("loadSettings()", nil)
	b.fill("#s-language", "en")
	b.click("#settings-form button[type=submit]")
	b.until("the language", "document.documentElement.lang === 'en' && document.querySelector('#s-dirty').hidden")
	// a few polls of the status loop pass
	time.Sleep(2500 * time.Millisecond)
	if b.is("!document.querySelector('#toast').hidden && (document.querySelector('#toast').textContent.includes('outside this window') || document.querySelector('#toast').textContent.includes('fora desta janela'))") {
		t.Error("the window reported its own save as a change made elsewhere")
	}
}

const changedElsewhere = "!document.querySelector('#toast').hidden && (document.querySelector('#toast').textContent.includes('outside this window') || document.querySelector('#toast').textContent.includes('fora desta janela'))"

func setTheme(t *testing.T, app *instance, theme string) {
	t.Helper()
	var settings map[string]any
	if err := app.call("GET", "settings", nil, &settings); err != nil {
		t.Fatal(err)
	}
	settings["interface"].(map[string]any)["theme"] = theme
	if err := app.call("PUT", "settings", settings, nil); err != nil {
		t.Fatal(err)
	}
}

// A change made elsewhere just after the window saved is still a change made
// elsewhere.
func TestChangeRightAfterASaveIsStillPickedUp(t *testing.T) {
	app, b := openInterface(t, nil)
	b.click("#nav [data-page=settings]")
	b.eval("loadSettings()", nil)
	b.fill("#s-language", "en")
	b.click("#settings-form button[type=submit]")
	b.until("the language", "document.documentElement.lang === 'en' && document.querySelector('#s-dirty').hidden")
	// a field that only redrawing the page updates
	var settings map[string]any
	if err := app.call("GET", "settings", nil, &settings); err != nil {
		t.Fatal(err)
	}
	settings["vertical"].(map[string]any)["address"] = "127.0.0.1:19999"
	if err := app.call("PUT", "settings", settings, nil); err != nil {
		t.Fatal(err)
	}
	b.until("the address set elsewhere", "document.querySelector('#s-vertical-address').value === '127.0.0.1:19999'")
}

// A command unrelated to the form, such as one from the top bar, must not let a
// later change made elsewhere redraw over what was typed and not saved.
func TestUnsavedEditsSurviveACommandAndAChangeElsewhere(t *testing.T) {
	app, b := openInterface(t, nil)
	b.click("#nav [data-page=settings]")
	b.eval("loadSettings()", nil)
	b.fill("#s-language", "en")
	b.eval(`(async () => { document.activeElement.blur(); await act("POST", "outputs/stop"); })()`, nil)
	setTheme(t, app, "light")
	b.until("the theme set elsewhere", "document.documentElement.dataset.theme === 'light'")
	time.Sleep(1500 * time.Millisecond)
	if !b.is("document.querySelector('#s-language').value === 'en'") {
		t.Error("an unsaved edit was lost")
	}
	if !b.is(changedElsewhere) {
		t.Error("the change made elsewhere was not reported")
	}
}

// What one window saves shows in another window of the same application.
func TestSettingsSavedInOneWindowAppearInAnother(t *testing.T) {
	app, first := openInterface(t, nil)
	second := startBrowser(t)
	second.open(app.url())
	second.until("the second window", "document.querySelector('#page-title').textContent")
	second.click("#nav [data-page=settings]")
	second.eval("loadSettings()", nil)

	first.click("#nav [data-page=settings]")
	first.eval("loadSettings()", nil)
	first.fill("#s-vertical-address", "127.0.0.1:19998")
	first.fill("#s-theme", "light")
	first.click("#settings-form button[type=submit]")
	second.until("the other window's save", "document.querySelector('#s-vertical-address').value === '127.0.0.1:19998' && document.documentElement.dataset.theme === 'light'")
}
