package ui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type uiSettings struct {
	AutoStartOutputs    bool
	DefaultDelaySeconds int
	AdjustStepSeconds   int
	Chat                struct{ FontSize int }
	PresetList          []uiPreset
	HotkeyProfiles      []struct{ ID, Name string }
	ActiveHotkeyProfile string
	ActiveTheme         string
	Themes              []struct {
		ID, Name string
		Colors   map[string]string
	}
}

type uiPreset struct {
	ID      string
	Name    string
	Seconds int
}

func settingsNow(t *testing.T, app *instance) (s uiSettings) {
	t.Helper()
	if err := app.call("GET", "settings", nil, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// send makes a request with any credential, or none.
func send(t *testing.T, app *instance, method, path string, body any, headers map[string]string) (int, map[string]any) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(method, "http://"+app.api+"/api/"+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

const submitName = "document.querySelector('#name-form').requestSubmit()"

func TestPresetsAreNamedReorderedAndShownAsButtons(t *testing.T) {
	app, b := openInterface(t, nil)
	b.click("#nav [data-page=delay]")
	b.until("the presets", "document.querySelector('#preset-rows .preset-row')")
	before := settingsNow(t, app).PresetList

	b.fill("#preset-rows .preset-row input.name", "Ranked")
	b.eval(`document.querySelectorAll('#preset-rows .preset-row')[0].querySelectorAll('button')[1].click()`, nil) // down
	b.eval("document.querySelector('#presets-form').requestSubmit()", nil)
	b.until("the saved button", "[...document.querySelectorAll('[data-role=presets] button')].some(x => x.textContent.startsWith('Ranked'))")

	after := settingsNow(t, app).PresetList
	if after[1].ID != before[0].ID || after[1].Name != "Ranked" || after[0].ID != before[1].ID {
		t.Fatalf("identity lost on rename and reorder: %+v then %+v", before[:2], after[:2])
	}
}

func TestShortcutProfilesAndApplicationShortcuts(t *testing.T) {
	app, b := openInterface(t, nil)
	b.click("#nav [data-page=hotkeys]")
	b.until("the profiles", "document.querySelector('#profile-select').options.length === 1 && document.querySelector('#hotkey-rows .keys')")

	b.click("#profile-new")
	b.until("the name dialog", "document.querySelector('#name-dialog').open")
	b.fill("#name-value", "Tournament")
	b.eval(submitName, nil)
	b.until("the new profile", "document.querySelector('#profile-select').options.length === 2")
	s := settingsNow(t, app)
	if s.HotkeyProfiles[1].Name != "Tournament" || s.ActiveHotkeyProfile != s.HotkeyProfiles[1].ID {
		t.Fatalf("profiles: %+v", s)
	}

	// an application shortcut works on a key press in the window, not while typing
	if err := app.call("PUT", "settings", map[string]any{"hotkeys": []map[string]any{
		{"keys": "Ctrl+Alt+D", "action": "enable", "seconds": 15, "scope": "app"},
	}}, nil); err != nil {
		t.Fatal(err)
	}
	b.click("#nav [data-page=delay]")
	b.eval("loadPreferences()", nil)
	b.until("the number field", "document.querySelector('#preset-step')")
	b.eval("document.querySelector('#preset-step').dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyD', ctrlKey: true, altKey: true, bubbles: true }))", nil)
	var state struct{ RequestedSeconds float64 }
	if err := app.call("GET", "delay", nil, &state); err != nil {
		t.Fatal(err)
	}
	if state.RequestedSeconds != 0 {
		t.Fatal("a shortcut ran while typing in a field")
	}
	b.eval("document.activeElement.blur(); document.body.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyD', ctrlKey: true, altKey: true, bubbles: true }))", nil)
	b.until("the delay", "status && status.delay.requestedSeconds === 15")
}

func TestThemesPreviewSaveAndReset(t *testing.T) {
	app, b := openInterface(t, nil)
	b.click("#nav [data-page=appearance]")
	b.until("the editor", "document.querySelector('#theme-colors input')")
	b.click("#theme-new")
	b.until("the name dialog", "document.querySelector('#name-dialog').open")
	b.fill("#name-value", "Mine")
	b.eval(submitName, nil)
	b.until("an editable theme", "!document.querySelector('#theme-actions').hidden")

	const shown = "document.documentElement.style.getPropertyValue('--accent')"
	b.eval(`(() => { const hex = document.querySelector('#theme-colors input[type=text]'); hex.value = '#aa3311'; hex.dispatchEvent(new Event('input')); })()`, nil)
	b.until("the preview", shown+" === '#aa3311'")
	b.click("#theme-cancel")
	b.until("the preview dropped", shown+" === ''")

	b.eval(`(() => { const hex = document.querySelector('#theme-colors input[type=text]'); hex.value = '#aa3311'; hex.dispatchEvent(new Event('input')); })()`, nil)
	b.click("#theme-save")
	b.until("saved", "settings.themes[0] && settings.themes[0].colors.accent === '#aa3311'")
	b.open("about:blank")
	b.open(app.url())
	b.until("the theme after reopening", shown+" === '#aa3311'")
	if settingsNow(t, app).ActiveTheme == "" {
		t.Fatal("the theme was not kept")
	}
}

func TestChatShowsUntrustedTextAsText(t *testing.T) {
	app, b := openInterface(t, nil)
	b.click("#nav [data-page=chat]")
	b.until("the switch", "document.querySelector('#chat-enabled')")
	b.click("#chat-enabled")
	b.until("the chat on", "settings.chat.enabled && !document.querySelector('#chat-simulate').disabled")
	if code, out := send(t, app, "POST", "chat/messages", map[string]string{
		"platform": "twitch", "author": `<img src=x onerror="window.owned=1">`, "text": "<script>window.owned=1</script>",
	}, map[string]string{"Authorization": "Bearer " + app.token}); code != http.StatusAccepted {
		t.Fatalf("publish: %d %v", code, out)
	}
	b.until("the message", "document.querySelector('#chat-feed li')")
	if !b.is("window.owned === undefined && !document.querySelector('#chat-feed img, #chat-feed script') && document.querySelector('#chat-feed').textContent.includes('<script>')") {
		t.Fatal("chat content was treated as markup")
	}
	b.click("#chat-clear")
	b.until("an empty feed", "document.querySelectorAll('#chat-feed li').length === 0")
}

func TestPairingIsApprovedInTheWindow(t *testing.T) {
	app, b := openInterface(t, nil)
	b.click("#nav [data-page=settings]")
	code, asked := send(t, app, "POST", "pair", map[string]any{
		"name": "Desk deck", "type": "streamdeck", "scopes": []string{"read", "delay", "sensitive"},
	}, map[string]string{"X-LDC-Pairing": "1"})
	if code != http.StatusCreated {
		t.Fatalf("pair: %d %v", code, asked)
	}
	b.until("the request", "document.querySelector('#pairing-requests kbd')")
	if !b.is("document.querySelector('#pairing-requests kbd').textContent === '" + asked["code"].(string) + "'") {
		t.Fatal("the window shows another code")
	}
	if b.is("document.querySelector('#pairing-requests input[value=sensitive]').checked") {
		t.Fatal("the sensitive permission is ticked by default")
	}
	b.eval("document.querySelector('#pairing-requests button.primary').click()", nil)
	b.until("the integration", "document.querySelector('#integrations-list li')")

	secret := map[string]string{"X-LDC-Pairing-Secret": asked["secret"].(string)}
	code, got := send(t, app, "GET", "pair/"+asked["id"].(string), nil, secret)
	if code != http.StatusOK {
		t.Fatalf("collect: %d %v", code, got)
	}
	auth := map[string]string{"Authorization": "Bearer " + got["token"].(string)}
	if code, _ := send(t, app, "GET", "integration/state", nil, auth); code != http.StatusOK {
		t.Fatalf("state: %d", code)
	}
	for _, path := range []string{"settings", "pairing", "chat", "integrations"} {
		if code, _ := send(t, app, "GET", path, nil, auth); code != http.StatusForbidden {
			t.Errorf("a paired plugin reached %s: %d", path, code)
		}
	}
	if code, _ := send(t, app, "POST", "commands/delay.live", nil, auth); code != http.StatusForbidden {
		t.Errorf("returning to live without the sensitive permission: %d", code)
	}
}

// fakeStreamerbot speaks the documented protocol without authentication, then
// runs a command action and delivers a chat message.
func fakeStreamerbot(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx := r.Context()
		_ = wsjson.Write(ctx, conn, map[string]any{"request": "Hello", "info": map[string]string{"version": "1.0.0"}})
		var subscribe struct{ ID string }
		if wsjson.Read(ctx, conn, &subscribe) != nil {
			return
		}
		_ = wsjson.Write(ctx, conn, map[string]string{"status": "ok", "id": subscribe.ID})
		send := func(source, kind string, data map[string]any) {
			_ = wsjson.Write(ctx, conn, map[string]any{"event": map[string]string{"source": source, "type": kind}, "data": data})
		}
		send("Raw", "Action", map[string]any{"name": "LDC delay.set 25"})
		send("Twitch", "ChatMessage", map[string]any{"user": map[string]string{"name": "viewer"}, "text": "from twitch"})
		for {
			var request map[string]any
			if wsjson.Read(ctx, conn, &request) != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://")
}

func TestStreamerbotIsConnectedFromSettings(t *testing.T) {
	address := fakeStreamerbot(t)
	app, b := openInterface(t, nil)
	if err := app.call("PUT", "settings", map[string]any{"chat": map[string]any{"enabled": true, "fontSize": 14, "history": 100}}, nil); err != nil {
		t.Fatal(err)
	}
	b.click("#nav [data-page=settings]")
	b.until("the card", "document.querySelector('#bot-scopes input')")
	if b.is("document.querySelector('#bot-scopes input[value=sensitive]').checked") {
		t.Fatal("the sensitive permission is ticked by default")
	}
	b.fill("#bot-address", address)
	b.click("#bot-enabled")
	b.eval("document.querySelector('#bot-scopes input[value=delay]').click()", nil)
	b.eval("document.querySelector('#bot-form').requestSubmit()", nil)
	b.until("connected", "document.querySelector('#bot-status').dataset.tone === 'good'")
	b.until("the command", "status && status.delay.requestedSeconds === 25")
	b.click("#nav [data-page=chat]")
	b.until("the chat message", "document.querySelector('#chat-feed').textContent.includes('from twitch')")
}

func TestVerticalVideoIsSetUpInTheInterface(t *testing.T) {
	address := freeAddress(t)
	app, b := openInterface(t, map[string]any{"vertical": map[string]any{"enabled": true, "address": address}})
	b.click("#nav [data-page=settings]")
	b.until("the card", "document.querySelector('#s-vertical').checked && !document.querySelector('#vertical-state').hidden")
	if !b.is("document.querySelector('#vertical-state').textContent.includes('" + address + "')") {
		t.Error("the card does not say where to publish")
	}
	b.click("#nav [data-page=platforms]")
	b.click("#add-platform")
	b.until("the choice of video", "!document.querySelector('#p-vertical-row').hidden")
	b.fill("#p-name", "Tall")
	b.fill("#p-url", "rtmp://127.0.0.1:1/live")
	b.fill("#p-key", "test-key")
	b.click("#p-vertical")
	b.click("#platform-form [type=submit]")
	b.until("the vertical destination", "status.platforms.length === 1 && status.platforms[0].vertical && document.querySelector('p.url').textContent.startsWith('Vertical')")
	var list []struct{ Vertical bool }
	if err := app.call("GET", "platforms", nil, &list); err != nil || len(list) != 1 || !list[0].Vertical {
		t.Fatalf("platforms = %+v, %v", list, err)
	}
}
