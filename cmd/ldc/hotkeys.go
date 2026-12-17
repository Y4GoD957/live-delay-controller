package main

import (
	"context"
	"errors"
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
	// refused tells the user that a shortcut was not run to keep protection;
	// nil when there is no tray to say it
	refused func()

	cancel   context.CancelFunc
	listener *hotkeys.Listener
}

// window carries a command out in the open window. With no window open, a
// navigation or compact request starts one on that page; a pin has nothing to
// act on and says so.
func (s *shortcuts) window(cmd control.WindowCommand) error {
	if desktop.WindowOpen(appName, s.configPath) {
		desktop.FocusWindow(appName, s.configPath)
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

// show opens the window and reports success only once it is there.
func (s *shortcuts) show() error {
	if err := openWindow(s.configPath, ""); err != nil {
		return err
	}
	for deadline := time.Now().Add(windowWait); !desktop.WindowOpen(appName, s.configPath); {
		if time.Now().After(deadline) {
			return control.ErrWindowUnconfirmed
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}

// hide asks the window to close itself to the tray, so that hiding never ends
// the application.
func (s *shortcuts) hide() error {
	if !desktop.WindowOpen(appName, s.configPath) {
		return nil
	}
	return s.controller.SendWindow(control.WindowCommand{Action: "hide"})
}

// windowWait is how long a window may take to appear.
const windowWait = 5 * time.Second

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

// registerDesktopCommands adds the commands that need this process: they start,
// show or hide the window, which the controller cannot do. The ones that move an
// open window replace the built-ins so a closed window is started instead of
// refused.
func (s *shortcuts) registerDesktopCommands() {
	c := s.controller
	page := []control.Param{{Name: "page", Kind: "text"}}
	mode := []control.Param{{Name: "mode", Kind: "text", Optional: true}}
	c.Register(control.CommandInfo{ID: "window.show", Risk: control.RiskNone, Shortcuts: []control.Shortcut{{Action: "openWindow"}}}, func(control.Args) error {
		return s.show()
	})
	c.Register(control.CommandInfo{ID: "window.hide", Risk: control.RiskNone, Shortcuts: []control.Shortcut{{Action: "hideWindow"}}}, func(control.Args) error {
		return s.hide()
	})
	c.Register(control.CommandInfo{ID: "window.toggle", Risk: control.RiskNone, Shortcuts: []control.Shortcut{{Action: "toggleWindow"}}}, func(control.Args) error {
		if desktop.WindowOpen(appName, s.configPath) {
			return s.hide()
		}
		return s.show()
	})
	c.Register(control.CommandInfo{ID: "window.navigate", Risk: control.RiskNone, Params: page, Shortcuts: []control.Shortcut{{Action: "openSettings"}, {Action: "openDiagnostics"}, {Action: "openOverview"},
		{Action: "openAlerts"}, {Action: "openIntegrations"}, {Action: "openChat"}, {Action: "openTransition"}, {Action: "openPlatforms"}}}, func(a control.Args) error {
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

// run carries out a pressed shortcut and reports how it went.
func (s *shortcuts) run(h config.Hotkey) {
	err := s.controller.RunShortcut(h)
	switch {
	case errors.Is(err, control.ErrForbidden):
		s.log.Info("hotkey refused to keep protection", "keys", h.Keys, "error", err)
		if s.refused != nil {
			s.refused()
		}
	case err != nil:
		s.log.Warn("hotkey failed", "keys", h.Keys, "error", err)
	default:
		s.log.Info("hotkey", "keys", h.Keys, "action", h.Action)
		if s.controller.Settings().Interface.HotkeySounds {
			desktop.Beep()
		}
	}
}

func (s *shortcuts) bind(keys []config.Hotkey) (bindings []hotkeys.Binding, problems []error) {
	c := s.controller
	s.desktopCommands.Do(s.registerDesktopCommands)
	for _, h := range keys {
		if h.Keys == "" || h.Disabled || h.Scope == config.ScopeApp {
			continue
		}
		combo, err := hotkeys.Parse(h.Keys)
		if err != nil {
			problems = append(problems, err)
			continue
		}

		if _, _, ok := control.CommandFor(h); !ok {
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
				c.RecordPress(h.Keys)
				if c.CapturingHotkey(h.Action) {
					return
				}
				title, screen := desktop.Focus()
				if c.TestingHotkey(control.HotkeyPress{
					Keys: h.Keys, Action: h.Action, At: time.Now(), Window: title, Screen: screen,
				}) {
					desktop.Beep()
					return
				}
				s.run(h)
			}()
		}})
	}
	return bindings, problems
}
