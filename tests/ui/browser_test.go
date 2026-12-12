// Package ui drives the real interface of a running application in a headless
// Microsoft Edge, through the DevTools protocol. It needs Edge and FFmpeg.
package ui

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// browser is one DevTools session with a page.
type browser struct {
	t    *testing.T
	conn *websocket.Conn

	mu     sync.Mutex
	next   int
	errors []string // exceptions and console errors of the page
}

func findEdge() string {
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		path := filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func startBrowser(t *testing.T) *browser {
	t.Helper()
	edge := findEdge()
	if edge == "" {
		t.Skip("Microsoft Edge not found")
	}
	profile, err := os.MkdirTemp("", "ldc-ui-edge-")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(edge, "--headless=new", "--disable-gpu", "--no-first-run", "--mute-audio",
		"--remote-debugging-port=0", "--user-data-dir="+profile, "about:blank")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		// the browser releases its files a moment after exiting
		for range 20 {
			if os.RemoveAll(profile) == nil {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
	})

	var port string
	waitUntil(t, 20*time.Second, "DevTools port", func() bool {
		data, err := os.ReadFile(filepath.Join(profile, "DevToolsActivePort"))
		if err != nil {
			return false
		}
		port, _, _ = strings.Cut(string(data), "\n")
		return port != ""
	})
	return attach(t, strings.TrimSpace(port))
}

// attach connects to the first page of a browser listening for DevTools on port.
func attach(t *testing.T, port string) *browser {
	t.Helper()
	return attachTo(t, port, "")
}

// attachTo connects to the first page whose address contains part.
func attachTo(t *testing.T, port, part string) *browser {
	t.Helper()
	var socket string
	waitUntil(t, 20*time.Second, "a page target", func() bool {
		res, err := http.Get("http://127.0.0.1:" + port + "/json/list")
		if err != nil {
			return false
		}
		defer res.Body.Close()
		var targets []struct {
			Type                 string `json:"type"`
			WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
			URL                  string `json:"url"`
		}
		if json.NewDecoder(res.Body).Decode(&targets) != nil {
			return false
		}
		for _, target := range targets {
			if target.Type == "page" && strings.Contains(target.URL, part) {
				socket = target.WebSocketDebuggerURL
				return true
			}
		}
		return false
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, socket, nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(64 << 20)
	b := &browser{t: t, conn: conn}
	t.Cleanup(func() { _ = conn.CloseNow() })
	b.call("Runtime.enable", nil)
	b.call("Page.enable", nil)
	return b
}

// call sends one command and returns its result, recording page errors seen
// while waiting.
func (b *browser) call(method string, params any) json.RawMessage {
	b.t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.next++
	data, err := json.Marshal(map[string]any{"id": b.next, "method": method, "params": params})
	if err != nil {
		b.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := b.conn.Write(ctx, websocket.MessageText, data); err != nil {
		b.t.Fatalf("%s: %v", method, err)
	}
	for {
		_, reply, err := b.conn.Read(ctx)
		if err != nil {
			b.t.Fatalf("%s: %v", method, err)
		}
		var message struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(reply, &message); err != nil {
			b.t.Fatal(err)
		}
		switch {
		case message.Method == "Runtime.exceptionThrown":
			b.errors = append(b.errors, string(message.Params))
		case message.Method == "Runtime.consoleAPICalled" && strings.Contains(string(message.Params), `"type":"error"`):
			b.errors = append(b.errors, string(message.Params))
		case message.ID == b.next:
			if message.Error != nil {
				b.t.Fatalf("%s: %s", method, message.Error.Message)
			}
			return message.Result
		}
	}
}

// eval runs a JavaScript expression, awaiting promises, and decodes its value.
func (b *browser) eval(expression string, result any) {
	b.t.Helper()
	raw := b.call("Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true, "awaitPromise": true})
	var reply struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails json.RawMessage `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		b.t.Fatal(err)
	}
	if len(reply.ExceptionDetails) > 0 {
		b.t.Fatalf("%s: %s", expression, reply.ExceptionDetails)
	}
	if result != nil {
		if err := json.Unmarshal(reply.Result.Value, result); err != nil {
			b.t.Fatalf("%s: %v (%s)", expression, err, reply.Result.Value)
		}
	}
}

func (b *browser) is(expression string) bool {
	b.t.Helper()
	var ok bool
	b.eval("!!("+expression+")", &ok)
	return ok
}

func (b *browser) until(what, expression string) {
	b.t.Helper()
	waitUntil(b.t, 20*time.Second, what, func() bool { return b.is(expression) })
}

// click presses an element the way a user would: it must exist, be visible and
// be enabled.
func (b *browser) click(selector string) {
	b.t.Helper()
	b.until("clickable "+selector, fmt.Sprintf(
		"[...document.querySelectorAll(%q)].some(e => e.getClientRects().length && !e.disabled)", selector))
	b.eval(fmt.Sprintf(
		"[...document.querySelectorAll(%q)].find(e => e.getClientRects().length && !e.disabled).click()", selector), nil)
}

func (b *browser) fill(selector, value string) {
	b.t.Helper()
	b.until("field "+selector, fmt.Sprintf("document.querySelector(%q)", selector))
	b.eval(fmt.Sprintf(`(() => { const e = document.querySelector(%q); e.value = %s;
		e.dispatchEvent(new Event('input', {bubbles: true})); e.dispatchEvent(new Event('change', {bubbles: true})) })()`,
		selector, strconv.Quote(value)), nil)
}

func (b *browser) open(url string) {
	b.t.Helper()
	b.call("Page.navigate", map[string]any{"url": url})
	b.until("page load", "document.readyState === 'complete'")
}

// viewport emulates a window of width x height CSS pixels at a display scale.
func (b *browser) viewport(width, height int, scale float64) {
	b.t.Helper()
	b.call("Emulation.setDeviceMetricsOverride", map[string]any{
		"width": width, "height": height, "deviceScaleFactor": scale, "mobile": false,
	})
}

// screenshot saves the visible page when a screenshot directory is set.
func (b *browser) screenshot(name string) {
	b.t.Helper()
	dir := os.Getenv("LDC_UI_SHOTS")
	if dir == "" {
		return
	}
	var reply struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(b.call("Page.captureScreenshot", map[string]any{"format": "png"}), &reply); err != nil {
		b.t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(reply.Data)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), data, 0o644); err != nil {
		b.t.Fatal(err)
	}
}

func waitUntil(t *testing.T, limit time.Duration, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(limit); !ok(); time.Sleep(150 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}
