package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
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
	configPath      string
	desktopCommands sync.Once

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

// commandFor maps a stored shortcut to a command of the shared catalog. The
// stored names are older than the catalog and stay valid.
func commandFor(h config.Hotkey) (id string, args control.Args, ok bool) {
	seconds := control.Args{}
	if h.Seconds > 0 {
		seconds["seconds"] = float64(h.Seconds)
	}
	switch h.Action {
	case "enable":
		return "delay.enable", seconds, true
	case "disable":
		return "delay.live", nil, true
	case "toggle":
		return "delay.toggle", nil, true
	case "increase":
		return "delay.increase", nil, true
	case "decrease":
		return "delay.decrease", nil, true
	case "protect":
		// the old toggle could also remove protection: it only arms it until the
		// user confirms it in the settings
		if h.Confirmed {
			return "protection.toggle", nil, true
		}
		return "protection.enable", seconds, true
	case "protectOn":
		return "protection.enable", seconds, true
	case "protectOff":
		return "protection.disable", nil, true
	case "openWindow":
		return "window.show", nil, true
	case "openSettings":
		return "window.navigate", control.Args{"page": "settings"}, true
	case "openDiagnostics":
		return "window.navigate", control.Args{"page": "diagnostics"}, true
	case "toggleCompact":
		return "window.compact", control.Args{"mode": "toggle"}, true
	case "toggleOnTop":
		return "window.onTop", control.Args{"mode": "toggle"}, true
	case "hideWindow":
		return "window.hide", nil, true
	case "toggleWindow":
		return "window.toggle", nil, true
	}
	return "", nil, false
}

// registerDesktopCommands adds the commands that need this process: they start,
// show or hide the window, which the controller cannot do. The ones that move an
// open window replace the built-ins so a closed window is started instead of
// refused.
func (s *shortcuts) registerDesktopCommands() {
	c := s.controller
	page := []control.Param{{Name: "page", Kind: "text"}}
	mode := []control.Param{{Name: "mode", Kind: "text", Optional: true}}
	c.Register(control.CommandInfo{ID: "window.show", Risk: control.RiskNone, Shortcuts: []control.Shortcut{{Action: "openWindow"}}}, func(control.Args) error {
		return openWindow(s.configPath, "")
	})
	c.Register(control.CommandInfo{ID: "window.hide", Risk: control.RiskNone, Shortcuts: []control.Shortcut{{Action: "hideWindow"}}}, func(control.Args) error {
		desktop.CloseWindow(appName)
		return nil
	})
	c.Register(control.CommandInfo{ID: "window.toggle", Risk: control.RiskNone, Shortcuts: []control.Shortcut{{Action: "toggleWindow"}}}, func(control.Args) error {
		if desktop.WindowOpen(appName) {
			desktop.CloseWindow(appName)
			return nil
		}
		return openWindow(s.configPath, "")
	})
	c.Register(control.CommandInfo{ID: "window.navigate", Risk: control.RiskNone, Params: page, Shortcuts: []control.Shortcut{{Action: "openSettings"}, {Action: "openDiagnostics"}}}, func(a control.Args) error {
		p, _ := a["page"].(string)
		return s.window(control.WindowCommand{Action: "navigate", Page: p})
	})
	c.Register(control.CommandInfo{ID: "window.compact", Risk: control.RiskNone, Params: mode, Shortcuts: []control.Shortcut{{Action: "toggleCompact"}}}, func(a control.Args) error {
		m, _ := a["mode"].(string)
		return s.window(control.WindowCommand{Action: "compact", Mode: orToggle(m)})
	})
	c.Register(control.CommandInfo{ID: "window.onTop", Risk: control.RiskNone, Params: mode, Shortcuts: []control.Shortcut{{Action: "toggleOnTop"}}}, func(a control.Args) error {
		m, _ := a["mode"].(string)
		return s.window(control.WindowCommand{Action: "onTop", Mode: orToggle(m)})
	})
}

func orToggle(mode string) string {
	if mode == "" {
		return "toggle"
	}
	return mode
}

func (s *shortcuts) bind(keys []config.Hotkey) (bindings []hotkeys.Binding, problems []error) {
	c := s.controller
	s.desktopCommands.Do(s.registerDesktopCommands)
	for _, h := range keys {
		if h.Keys == "" || h.Disabled {
			continue
		}
		combo, err := hotkeys.Parse(h.Keys)
		if err != nil {
			problems = append(problems, err)
			continue
		}

		id, args, ok := commandFor(h)
		if !ok {
			continue // rejected by settings validation
		}
		action := func() error {
			if id == "protection.disable" && !h.Confirmed {
				return fmt.Errorf("%w: confirm this shortcut in the settings to let it remove protection", control.ErrForbidden)
			}
			return c.ExecuteAllowing(id, args, h.Confirmed)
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
