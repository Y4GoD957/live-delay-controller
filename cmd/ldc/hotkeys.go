package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
	"github.com/Y4GoD957/live-delay-controller/internal/hotkeys"
)

// debounce ignores a repeated press, so a double tap does not undo a toggle.
const debounce = 300 * time.Millisecond

// shortcuts keeps the global hotkeys registered as configured.
type shortcuts struct {
	ctx        context.Context
	controller *control.Controller
	log        *slog.Logger
	// configPath lets the shortcuts that open the window start it
	configPath string

	cancel   context.CancelFunc
	listener *hotkeys.Listener
}

// window carries a command out in the open window. With no window open, a
// navigation or compact request starts one on that page; a pin has nothing to
// act on and says so.
func (s *shortcuts) window(cmd control.WindowCommand) error {
	if desktop.WindowOpen(appName) {
		desktop.FocusWindow(appName)
		return s.controller.SendWindow(cmd)
	}
	switch {
	case cmd.Action == "navigate":
		return openWindow(s.configPath, cmd.Page)
	case cmd.Action == "compact" && cmd.Mode != "off":
		return openWindow(s.configPath, "compact")
	}
	return fmt.Errorf("the window is not open")
}

func (s *shortcuts) close() {
	if s.listener != nil {
		s.cancel()
		s.listener.Wait()
		s.listener = nil
	}
}

// apply replaces the registered shortcuts and returns those that failed. It is
// called with the controller locked, so it must not call back into it.
func (s *shortcuts) apply(keys []config.Hotkey) []string {
	s.close()
	bindings, errs := s.bind(keys)
	ctx, cancel := context.WithCancel(s.ctx)
	listener, conflicts := hotkeys.Listen(ctx, bindings)
	s.cancel, s.listener = cancel, listener

	var problems []string
	for _, err := range append(errs, conflicts...) {
		s.log.Warn("hotkey not registered", "error", err)
		problems = append(problems, err.Error())
	}
	return problems
}

func (s *shortcuts) bind(keys []config.Hotkey) (bindings []hotkeys.Binding, problems []error) {
	c := s.controller
	for _, h := range keys {
		if h.Keys == "" || h.Disabled {
			continue
		}
		combo, err := hotkeys.Parse(h.Keys)
		if err != nil {
			problems = append(problems, err)
			continue
		}

		d := time.Duration(h.Seconds) * time.Second
		action := map[string]func() error{
			"enable":     func() error { return c.Enable(d) },
			"disable":    c.Disable,
			"toggle":     c.Toggle,
			"protect":    c.ToggleProtection,
			"protectOn":  func() error { return c.Protect(d) },
			"protectOff": c.Unprotect,
			// bring the window forward; an open window is only focused, not moved
			// to the page
			"openWindow":      func() error { return openWindow(s.configPath, "") },
			"openSettings":    func() error { return s.window(control.WindowCommand{Action: "navigate", Page: "settings"}) },
			"openDiagnostics": func() error { return s.window(control.WindowCommand{Action: "navigate", Page: "diagnostics"}) },
			"toggleCompact":   func() error { return s.window(control.WindowCommand{Action: "compact", Mode: "toggle"}) },
			"toggleOnTop":     func() error { return s.window(control.WindowCommand{Action: "onTop", Mode: "toggle"}) },
			"hideWindow": func() error {
				desktop.CloseWindow(appName)
				return nil
			},
			"toggleWindow": func() error {
				if desktop.WindowOpen(appName) {
					desktop.CloseWindow(appName)
					return nil
				}
				return openWindow(s.configPath, "")
			},
			"increase": func() error { return c.Step(1) },
			"decrease": func() error { return c.Step(-1) },
		}[h.Action]
		if action == nil {
			continue // rejected by settings validation
		}

		var last time.Time
		bindings = append(bindings, hotkeys.Binding{Combo: combo, Label: h.Keys, Action: func() {
			if time.Since(last) < debounce {
				return
			}
			last = time.Now()
			// not on the listener thread: apply waits for it while holding the
			// controller lock that the action needs
			go func() {
				title, screen := desktop.Focus()
				if c.TestingHotkey(control.HotkeyPress{
					Keys: h.Keys, Action: h.Action, At: time.Now(), Window: title, Screen: screen,
				}) {
					desktop.Beep()
					return
				}
				if err := action(); err != nil {
					s.log.Warn("hotkey failed", "keys", h.Keys, "error", err)
					return
				}
				s.log.Info("hotkey", "keys", h.Keys, "action", h.Action)
				if c.Settings().Interface.HotkeySounds {
					desktop.Beep()
				}
			}()
		}})
	}
	return bindings, problems
}
