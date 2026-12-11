package main

import (
	"context"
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
			"openSettings":    func() error { return openWindow(s.configPath, "settings") },
			"openDiagnostics": func() error { return openWindow(s.configPath, "diagnostics") },
			"increase":        func() error { return c.Step(1) },
			"decrease":        func() error { return c.Step(-1) },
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
