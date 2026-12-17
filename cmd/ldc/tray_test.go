package main

import (
	"bytes"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

// The tray asks for no confirmation, so only the entries that say they remove
// protection may do it.
func TestTrayMenuDoesNotLowerProtectionUnasked(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pipeline := app.New(app.Options{MaxDelay: 5 * time.Minute, MaxBytes: 1 << 20, Retry: output.DefaultPolicy(), Logger: log})
	c, err := control.New(pipeline, config.Default(), filepath.Join(t.TempDir(), "config.json"), &secrets.Memory{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Protect(2 * time.Minute); err != nil {
		t.Fatal(err)
	}
	m := newTray(c, "", func() {}, log)
	removes := map[string]bool{m.text("disable"): true, m.text("protect"): true}

	// a shorter preset is not even offered; a longer one still is
	for _, item := range m.menu() {
		for _, preset := range item.Submenu {
			if preset.Label == "30 s" && !preset.Disabled {
				t.Error("a preset below the protected delay is offered")
			}
			if preset.Label == "180 s" && preset.Disabled {
				t.Error("a preset above the protected delay is not offered")
			}
		}
	}

	var try func(items []desktop.MenuItem)
	try = func(items []desktop.MenuItem) {
		for _, item := range items {
			try(item.Submenu)
			label := item.Label
			if item.Action == nil || item.Disabled || removes[label] || label == m.text("open") ||
				label == m.text("settings") || label == m.text("exit") {
				continue
			}
			item.Action()
			if d := c.Delay(); d.Protection == "disabled" || d.RequestedSeconds < 120 {
				t.Fatalf("%q lowered protection: %+v", label, d)
			}
		}
	}
	try(m.menu())
}

// The same holds for every stored shortcut the user has not confirmed.
func TestUnconfirmedShortcutsDoNotLowerProtection(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pipeline := app.New(app.Options{MaxDelay: 5 * time.Minute, MaxBytes: 1 << 20, Retry: output.DefaultPolicy(), Logger: log})
	c, err := control.New(pipeline, config.Default(), filepath.Join(t.TempDir(), "config.json"), &secrets.Memory{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Protect(2 * time.Minute); err != nil {
		t.Fatal(err)
	}
	for _, h := range []config.Hotkey{
		{Action: "enable", Seconds: 1},
		{Action: "disable"},
		{Action: "toggle"},
		{Action: "decrease"},
		{Action: "decrease", Seconds: 1000},
		{Action: "protect", Seconds: 1},
		{Action: "protectOn", Seconds: 1},
		{Action: "protectOff"},
	} {
		// refused or ignored, either way protection must hold
		err := c.RunShortcut(h)
		if d := c.Delay(); d.Protection == "disabled" || d.RequestedSeconds != 120 {
			t.Fatalf("%+v lowered protection (error %v): %+v", h, err, d)
		}
	}
	if err := c.RunShortcut(config.Hotkey{Action: "increase"}); err != nil || c.Delay().RequestedSeconds != 180 {
		t.Fatalf("raising was refused: %v, %+v", err, c.Delay())
	}
}

// Keeping protection is not a failure: it must not reach the log as a warning,
// which would be shown as a streaming problem, and the user is told why.
func TestARefusedCommandIsExplainedNotReportedAsAProblem(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewTextHandler(&out, nil))
	pipeline := app.New(app.Options{MaxDelay: 5 * time.Minute, MaxBytes: 1 << 20, Retry: output.DefaultPolicy(), Logger: log})
	c, err := control.New(pipeline, config.Default(), filepath.Join(t.TempDir(), "config.json"), &secrets.Memory{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Protect(2 * time.Minute); err != nil {
		t.Fatal(err)
	}
	m := newTray(c, "", func() {}, log)
	told := false
	keys := &shortcuts{controller: c, log: log, refused: func() { told = true }}

	out.Reset()
	m.do("toggle", m.keeping("delay.toggle", nil))()
	keys.run(config.Hotkey{Keys: "Ctrl+Alt+F9", Action: "disable"})

	if !told {
		t.Error("the refused shortcut was not reported to the user")
	}
	if _, ok := m.notified["refusedMenu"]; !ok {
		t.Error("the refused menu entry raised no notification")
	}
	if strings.Contains(out.String(), "level=WARN") {
		t.Errorf("a refusal was logged as a problem:\n%s", out.String())
	}
	if d := c.Delay(); d.RequestedSeconds != 120 || d.Protection == "disabled" {
		t.Errorf("protection was not kept: %+v", d)
	}
}

// Removing protection from the menu asks first, and does nothing when refused.
func TestTheMenuAsksBeforeRemovingProtection(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pipeline := app.New(app.Options{MaxDelay: 5 * time.Minute, MaxBytes: 1 << 20, Retry: output.DefaultPolicy(), Logger: log})
	c, err := control.New(pipeline, config.Default(), filepath.Join(t.TempDir(), "config.json"), &secrets.Memory{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Protect(2 * time.Minute); err != nil {
		t.Fatal(err)
	}
	m := newTray(c, "", func() {}, log)
	agree, asked := false, 0
	m.ask = func(string) bool { asked++; return agree }

	for _, run := range []func() error{
		m.leaveProtection(c.GoLive, c.Disable),
		m.leaveProtection(c.ToggleProtection, c.ToggleProtection),
	} {
		if err := run(); err != nil {
			t.Fatal(err)
		}
	}
	if d := c.Delay(); asked != 2 || d.RequestedSeconds != 120 || d.Protection == "disabled" {
		t.Fatalf("asked %d times, %+v", asked, d)
	}

	agree = true
	if err := m.leaveProtection(c.GoLive, c.Disable)(); err != nil {
		t.Fatal(err)
	}
	if d := c.Delay(); d.RequestedSeconds != 0 || d.Protection != "disabled" {
		t.Errorf("after agreeing: %+v", d)
	}
}
