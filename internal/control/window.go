package control

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrNoWindow is returned when no window took the command in time. The command
// did not run and will not run later.
var ErrNoWindow = errors.New("no window answered")

// ErrWindowUnconfirmed is returned when a window took the command but did not
// confirm it in time: it may or may not have run.
var ErrWindowUnconfirmed = errors.New("the window took the command but did not confirm it; it may have run")

// ErrShuttingDown is returned for a command that was still waiting when the
// application began to exit. It did not run.
var ErrShuttingDown = errors.New("the application is shutting down")

// WindowCommand asks the open window to change what it shows. The window runs in
// its own process and already polls the status, so the command rides on it and
// the window acknowledges it: the sender learns whether it really happened.
type WindowCommand struct {
	ID     uint64 `json:"id"`
	Action string `json:"action"` // see windowActions
	Page   string `json:"page,omitempty"`
	// Mode is "on", "off" or "toggle" for the actions that have a state.
	Mode string `json:"mode,omitempty"`
}

// WindowPages are the pages a navigation command may name.
var WindowPages = []string{"overview", "delay", "protection", "platforms", "obs", "transition",
	"hotkeys", "performance", "diagnostics", "logs", "settings", "about", "compact",
	"alerts", "integrations", "chat", "appearance"}

var windowActions = map[string]bool{"navigate": true, "compact": true, "onTop": true, "hide": true}

// windowTimeout is how long a command waits, in total, from the moment it is sent.
const windowTimeout = 3 * time.Second

// windowCall is one command from the moment it is sent until it is acknowledged,
// expires or the application exits.
type windowCall struct {
	cmd       WindowCommand
	delivered bool // the window took it: from then on its outcome can be uncertain
	done      chan struct{}
}

// windowChannel hands commands to the window one at a time and in order: a
// second command waits for the first instead of replacing it, and each is
// handed out at most once, so a window that restarts cannot run it twice.
type windowChannel struct {
	mu      sync.Mutex
	last    uint64
	active  *windowCall
	slot    chan struct{}
	closing chan struct{}
	closed  bool
}

func (w *windowChannel) init() {
	if w.slot == nil {
		w.slot = make(chan struct{}, 1)
		w.closing = make(chan struct{})
	}
}

// Valid reports whether the command can be sent.
func (w WindowCommand) Valid() error {
	if !windowActions[w.Action] {
		return fmt.Errorf("%w: unknown window action %q", ErrInvalid, w.Action)
	}
	switch w.Action {
	case "hide":
		return nil
	case "navigate":
		for _, p := range WindowPages {
			if p == w.Page {
				return nil
			}
		}
		return fmt.Errorf("%w: unknown page %q", ErrInvalid, w.Page)
	default:
		switch w.Mode {
		case "on", "off", "toggle":
			return nil
		}
		return fmt.Errorf("%w: mode must be on, off or toggle", ErrInvalid)
	}
}

// SendWindow delivers a command to the open window and waits for its
// acknowledgment, for at most windowTimeout in all, including any wait for
// commands sent before it. A command that did not start by then never runs.
func (c *Controller) SendWindow(cmd WindowCommand) error {
	return c.window.send(cmd, windowTimeout)
}

// TakeWindowCommand is what the window asks for: the command waiting for it, once.
func (c *Controller) TakeWindowCommand() *WindowCommand { return c.window.take() }

// AckWindow records that the window carried out command id.
func (c *Controller) AckWindow(id uint64) { c.window.ack(id) }

// CloseWindowChannel ends every wait: commands that nobody took fail at once.
func (c *Controller) CloseWindowChannel() { c.window.close() }

func (w *windowChannel) send(cmd WindowCommand, timeout time.Duration) error {
	if err := cmd.Valid(); err != nil {
		return err
	}
	w.mu.Lock()
	w.init()
	slot, closing := w.slot, w.closing
	closed := w.closed
	w.mu.Unlock()
	if closed {
		return ErrShuttingDown
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select { // wait for the commands ahead of this one
	case slot <- struct{}{}:
	case <-timer.C:
		return ErrNoWindow
	case <-closing:
		return ErrShuttingDown
	}
	defer func() { <-slot }()

	w.mu.Lock()
	w.last++
	call := &windowCall{cmd: cmd, done: make(chan struct{})}
	call.cmd.ID = w.last
	w.active = call
	w.mu.Unlock()

	var outcome error
	select {
	case <-call.done:
		return nil
	case <-timer.C:
		outcome = ErrNoWindow
	case <-closing:
		outcome = ErrShuttingDown
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	select { // acknowledged while the timer fired
	case <-call.done:
		return nil
	default:
	}
	if w.active == call {
		w.active = nil
	}
	if call.delivered {
		return ErrWindowUnconfirmed
	}
	return outcome
}

func (w *windowChannel) take() *WindowCommand {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.active == nil || w.active.delivered {
		return nil
	}
	w.active.delivered = true
	cmd := w.active.cmd
	return &cmd
}

func (w *windowChannel) ack(id uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.active == nil || w.active.cmd.ID != id || !w.active.delivered {
		return // late, duplicate, unknown or never handed out: nothing to do
	}
	close(w.active.done)
	w.active = nil
}

func (w *windowChannel) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.init()
	if !w.closed {
		w.closed = true
		close(w.closing)
	}
}

// ShuttingDown reports that the application is closing, so that requests waiting
// for something to change return now.
func (c *Controller) ShuttingDown() bool {
	c.window.mu.Lock()
	defer c.window.mu.Unlock()
	return c.window.closed
}
