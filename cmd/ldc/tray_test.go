package main

import (
	"io"
	"log/slog"
	"path/filepath"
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

// The same holds for what the shortcuts call.
func TestShortcutActionsDoNotLowerProtection(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pipeline := app.New(app.Options{MaxDelay: 5 * time.Minute, MaxBytes: 1 << 20, Retry: output.DefaultPolicy(), Logger: log})
	c, err := control.New(pipeline, config.Default(), filepath.Join(t.TempDir(), "config.json"), &secrets.Memory{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Protect(2 * time.Minute); err != nil {
		t.Fatal(err)
	}
	for name, action := range map[string]func() error{
		"enable":   func() error { return c.EnableKeeping(time.Second) },
		"toggle":   c.ToggleKeeping,
		"decrease": func() error { return c.StepKeeping(-1) },
		"set":      func() error { return c.SetDelayKeeping(0) },
	} {
		if err := action(); err == nil {
			t.Errorf("%s was accepted", name)
		}
		if d := c.Delay(); d.Protection == "disabled" || d.RequestedSeconds != 120 {
			t.Fatalf("%s lowered protection: %+v", name, d)
		}
	}
	if err := c.StepKeeping(1); err != nil || c.Delay().RequestedSeconds != 180 {
		t.Fatalf("raising was refused: %v, %+v", err, c.Delay())
	}
}
