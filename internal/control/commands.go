package control

import (
	"errors"
	"fmt"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"sort"
	"sync"
	"time"
)

// CommandsVersion is the version of the command catalog contract.
const CommandsVersion = 1

// Risk classifies what a command can cost the broadcast. Interfaces that fire
// commands without a person looking (shortcuts, control surfaces) must not bind
// a risky one unless the user asked for it explicitly.
type Risk string

const (
	// RiskNone changes nothing about what viewers can see.
	RiskNone Risk = "none"
	// RiskDelay changes the delay; protection keeps holding, whoever runs it.
	RiskDelay Risk = "delay"
	// RiskProtection can remove the protection guarantee or show newer gameplay.
	RiskProtection Risk = "protection"
)

// Param describes one parameter a command takes.
type Param struct {
	Name     string  `json:"name"`
	Kind     string  `json:"kind"` // "seconds" or "text"
	Optional bool    `json:"optional,omitempty"`
	Min      float64 `json:"min,omitempty"`
	Max      float64 `json:"max,omitempty"`
}

// CommandInfo is what an interface learns about a command. Names shown to people
// are the interface's to translate; ID is stable.
type CommandInfo struct {
	ID     string  `json:"id"`
	Risk   Risk    `json:"risk"`
	Params []Param `json:"params,omitempty"`
	// Shortcuts are the stored shortcut identifiers that run this command. They
	// stay stable so saved configurations keep working.
	Shortcuts []Shortcut `json:"shortcuts,omitempty"`
}

// Shortcut is one way to bind a command to keys. Seconds says the shortcut takes
// a number of seconds.
type Shortcut struct {
	Action  string `json:"action"`
	Seconds bool   `json:"seconds,omitempty"`
	Preset  bool   `json:"preset,omitempty"` // takes a preset
}

// Args are the parameters of one execution.
type Args map[string]any

// seconds reads a numeric parameter, or def when it is absent.
func (a Args) seconds(name string, def float64) (float64, error) {
	v, ok := a[name]
	if !ok || v == nil {
		return def, nil
	}
	f, ok := v.(float64)
	if !ok || f != f || f < 0 || f > 1e6 {
		return 0, fmt.Errorf("%w: parameter %q must be a number of seconds", ErrInvalid, name)
	}
	return f, nil
}

type command struct {
	CommandInfo
	run func(Args) error
}

type commandSet struct {
	mu       sync.Mutex
	byID     map[string]command
	builtins sync.Once
}

// Register adds or replaces a command. The desktop process registers the ones
// that need it (showing the window, for example).
func (c *Controller) Register(info CommandInfo, run func(Args) error) {
	c.registerBuiltins() // so that a registration replaces a built-in, not the reverse
	c.add(info, run)
}

func (c *Controller) add(info CommandInfo, run func(Args) error) {
	c.commands.mu.Lock()
	defer c.commands.mu.Unlock()
	if c.commands.byID == nil {
		c.commands.byID = map[string]command{}
	}
	c.commands.byID[info.ID] = command{CommandInfo: info, run: run}
}

// Commands lists the catalog, in a stable order.
func (c *Controller) Commands() []CommandInfo {
	c.registerBuiltins()
	c.commands.mu.Lock()
	defer c.commands.mu.Unlock()
	out := make([]CommandInfo, 0, len(c.commands.byID))
	for _, cmd := range c.commands.byID {
		out = append(out, cmd.CommandInfo)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ErrForbidden is returned when a caller may not run a command.
var ErrForbidden = errors.New("not permitted")

// allowKey carries, inside the command, whether the caller may weaken
// protection. It is added here after the parameters are checked, so no caller can
// pass it, and it is not a declared parameter.
const allowKey = "\x00allowWeaken"

// ExecuteAllowing runs a command for an unattended caller (a shortcut). allow is
// the user's stored confirmation for that caller; without it a command that would
// weaken protection is refused when it runs, judged on the engine's state at that
// moment.
func (c *Controller) ExecuteAllowing(id string, args Args, allow bool) error {
	c.registerBuiltins()
	c.commands.mu.Lock()
	cmd, ok := c.commands.byID[id]
	c.commands.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: unknown command %q", ErrInvalid, id)
	}
	known := map[string]bool{}
	for _, p := range cmd.Params {
		known[p.Name] = true
	}
	next := Args{allowKey: allow}
	for name, v := range args {
		if !known[name] {
			return fmt.Errorf("%w: command %s has no parameter %q", ErrInvalid, id, name)
		}
		next[name] = v
	}
	return cmd.run(next)
}

func allowed(a Args) bool { v, _ := a[allowKey].(bool); return v }

// refused reports an unattended caller without the permission to weaken
// protection. The user at the interface is neither.
func refused(a Args) bool { v, unattended := a[allowKey].(bool); return unattended && !v }

// delayChange is what every ordinary delay command does, whoever runs it and
// whatever it was allowed: under protection it can only raise what is held.
func (c *Controller) delayChange(d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setDelay(d)
}

// ExecuteExternal runs a command for a caller that is not the user at the
// interface: the local API and, later, control surfaces and automation. A token
// proves who is asking, not that the user agreed to let it remove protection, so
// commands of risk "protection" are refused until an integration has its own
// scoped permission.
func (c *Controller) ExecuteExternal(id string, args Args) error {
	c.registerBuiltins()
	c.commands.mu.Lock()
	cmd, ok := c.commands.byID[id]
	c.commands.mu.Unlock()
	if ok && cmd.Risk == RiskProtection {
		return fmt.Errorf("%w: %s can remove protection and has no permission for this caller", ErrForbidden, id)
	}
	return c.ExecuteAllowing(id, args, false)
}

// Execute runs a command through the same handlers the interface uses. Unknown
// parameters are refused, so a typo cannot silently do something else.
func (c *Controller) Execute(id string, args Args) error {
	c.registerBuiltins()
	c.commands.mu.Lock()
	cmd, ok := c.commands.byID[id]
	c.commands.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: unknown command %q", ErrInvalid, id)
	}
	known := map[string]bool{}
	for _, p := range cmd.Params {
		known[p.Name] = true
	}
	for name := range args {
		if !known[name] {
			return fmt.Errorf("%w: command %s has no parameter %q", ErrInvalid, id, name)
		}
	}
	return cmd.run(args)
}

var seconds = []Param{{Name: "seconds", Kind: "seconds", Optional: true, Min: 0, Max: 1e6}}

func (c *Controller) registerBuiltins() { c.commands.builtins.Do(c.addBuiltins) }

func (c *Controller) addBuiltins() {
	d := func(a Args) (time.Duration, error) {
		s, err := a.seconds("seconds", 0)
		return time.Duration(s * float64(time.Second)), err
	}
	c.add(CommandInfo{ID: "delay.enable", Risk: RiskDelay, Params: seconds, Shortcuts: []Shortcut{{Action: "enable", Seconds: true}}}, func(a Args) error {
		v, err := d(a)
		if err != nil {
			return err
		}
		if v == 0 {
			c.mu.Lock()
			v = time.Duration(c.cfg.DefaultDelaySeconds) * time.Second
			c.mu.Unlock()
		}
		return c.delayChange(v)
	})
	c.add(CommandInfo{ID: "delay.set", Risk: RiskDelay, Params: []Param{{Name: "seconds", Kind: "seconds", Max: 1e6}}}, func(a Args) error {
		if _, ok := a["seconds"]; !ok {
			return fmt.Errorf("%w: seconds is required", ErrInvalid)
		}
		v, err := d(a)
		if err != nil {
			return err
		}
		return c.delayChange(v)
	})
	c.add(CommandInfo{ID: "delay.toggle", Risk: RiskDelay, Shortcuts: []Shortcut{{Action: "toggle"}}}, func(a Args) error {
		c.mu.Lock()
		live := c.pipeline.Engine.Status(time.Now()).Requested == 0
		last := c.last
		c.mu.Unlock()
		if live {
			return c.delayChange(last)
		}
		return c.delayChange(0)
	})
	// stepping goes through the same guard as setting a delay: an unattended
	// caller cannot step protection down
	step := func(direction int) func(Args) error {
		return func(a Args) error {
			amount, err := d(a)
			if err != nil {
				return err
			}
			next, ok := c.stepTarget(direction, amount)
			if !ok {
				return nil
			}
			return c.delayChange(next)
		}
	}
	c.add(CommandInfo{ID: "delay.increase", Risk: RiskDelay, Params: seconds, Shortcuts: []Shortcut{{Action: "increase", Seconds: true}}}, step(1))
	c.add(CommandInfo{ID: "delay.decrease", Risk: RiskDelay, Params: seconds, Shortcuts: []Shortcut{{Action: "decrease", Seconds: true}}}, step(-1))
	c.add(CommandInfo{ID: "delay.preset", Risk: RiskDelay, Params: []Param{{Name: "preset", Kind: "text"}}, Shortcuts: []Shortcut{{Action: "preset", Preset: true}}}, func(a Args) error {
		ref, _ := a["preset"].(string)
		p, err := c.preset(ref)
		if err != nil {
			return err
		}
		return c.delayChange(time.Duration(p.Seconds) * time.Second)
	})
	// going live shows current gameplay: not for a shortcut bound by default
	c.add(CommandInfo{ID: "delay.live", Risk: RiskProtection, Shortcuts: []Shortcut{{Action: "disable"}}}, func(a Args) error {
		// without the permission it is an ordinary change, which protection refuses
		if allowed(a) {
			return c.GoLive()
		}
		return c.delayChange(0)
	})
	c.add(CommandInfo{ID: "protection.enable", Risk: RiskNone, Params: seconds, Shortcuts: []Shortcut{{Action: "protectOn", Seconds: true}}}, func(a Args) error {
		v, err := d(a)
		if err != nil {
			return err
		}
		return c.Protect(v)
	})
	c.add(CommandInfo{ID: "protection.change", Risk: RiskProtection, Params: []Param{{Name: "seconds", Kind: "seconds", Max: 1e6}}}, func(a Args) error {
		if _, ok := a["seconds"]; !ok {
			return fmt.Errorf("%w: seconds is required", ErrInvalid)
		}
		v, err := d(a)
		if err != nil {
			return err
		}
		if refused(a) {
			return fmt.Errorf("%w: lowering protection needs permission", ErrForbidden)
		}
		return c.ChangeProtection(v)
	})
	c.add(CommandInfo{ID: "protection.disable", Risk: RiskProtection, Shortcuts: []Shortcut{{Action: "protectOff"}}}, func(a Args) error {
		if refused(a) {
			return fmt.Errorf("%w: removing protection needs permission", ErrForbidden)
		}
		return c.Unprotect()
	})
	c.add(CommandInfo{ID: "protection.toggle", Risk: RiskProtection, Shortcuts: []Shortcut{{Action: "protect", Seconds: true}}}, func(a Args) error {
		if refused(a) && c.Delay().Protection != string(delay.ProtectionDisabled) {
			return fmt.Errorf("%w: removing protection needs permission", ErrForbidden)
		}
		return c.ToggleProtection()
	})
	page := []Param{{Name: "page", Kind: "text"}}
	c.add(CommandInfo{ID: "window.navigate", Risk: RiskNone, Params: page}, func(a Args) error {
		p, _ := a["page"].(string)
		return c.SendWindow(WindowCommand{Action: "navigate", Page: p})
	})
	c.add(CommandInfo{ID: "window.compact", Risk: RiskNone, Params: []Param{{Name: "mode", Kind: "text", Optional: true}}}, func(a Args) error {
		m, _ := a["mode"].(string)
		if m == "" {
			m = "toggle"
		}
		return c.SendWindow(WindowCommand{Action: "compact", Mode: m})
	})
	c.add(CommandInfo{ID: "window.onTop", Risk: RiskNone, Params: []Param{{Name: "mode", Kind: "text", Optional: true}}}, func(a Args) error {
		m, _ := a["mode"].(string)
		if m == "" {
			m = "toggle"
		}
		return c.SendWindow(WindowCommand{Action: "onTop", Mode: m})
	})
}
