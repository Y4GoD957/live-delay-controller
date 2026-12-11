package control

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrNoWindow is returned when no open window acknowledged a command in time.
var ErrNoWindow = errors.New("no window answered")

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
	"hotkeys", "performance", "diagnostics", "logs", "settings", "about", "compact"}

var windowActions = map[string]bool{"navigate": true, "compact": true, "onTop": true}

// windowTimeout is how long a command waits for the window.
const windowTimeout = 3 * time.Second

type windowChannel struct {
	mu      sync.Mutex
	last    uint64
	pending *WindowCommand
	done    map[uint64]chan struct{}
}

// Valid reports whether the command can be sent.
func (w WindowCommand) Valid() error {
	if !windowActions[w.Action] {
		return fmt.Errorf("%w: unknown window action %q", ErrInvalid, w.Action)
	}
	switch w.Action {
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
// acknowledgment. A newer command replaces one that nobody picked up.
func (c *Controller) SendWindow(cmd WindowCommand) error {
	return c.window.send(cmd, windowTimeout)
}

// WindowCommand is the command the window has not acknowledged yet, if any.
func (c *Controller) WindowCommand() *WindowCommand { return c.window.current() }

// AckWindow records that the window carried out command id.
func (c *Controller) AckWindow(id uint64) { c.window.ack(id) }

func (w *windowChannel) send(cmd WindowCommand, timeout time.Duration) error {
	if err := cmd.Valid(); err != nil {
		return err
	}
	w.mu.Lock()
	w.last++
	cmd.ID = w.last
	done := make(chan struct{})
	if w.done == nil {
		w.done = map[uint64]chan struct{}{}
	}
	w.done[cmd.ID] = done
	w.pending = &cmd
	w.mu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return nil
	case <-timer.C:
		w.mu.Lock()
		delete(w.done, cmd.ID)
		if w.pending != nil && w.pending.ID == cmd.ID {
			w.pending = nil
		}
		w.mu.Unlock()
		return ErrNoWindow
	}
}

func (w *windowChannel) current() *WindowCommand {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pending == nil {
		return nil
	}
	cmd := *w.pending
	return &cmd
}

func (w *windowChannel) ack(id uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	done, ok := w.done[id]
	if !ok {
		return // late, duplicate or unknown: nothing to do
	}
	delete(w.done, id)
	close(done)
	if w.pending != nil && w.pending.ID == id {
		w.pending = nil
	}
}
