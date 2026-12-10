//go:build !windows

package hotkeys

import (
	"context"
	"errors"
)

// Binding is a combination and what it does.
type Binding struct {
	Combo  Combo
	Label  string
	Action func()
}

// Listener holds the registered shortcuts.
type Listener struct{}

// Listen is not implemented outside Windows yet.
func Listen(context.Context, []Binding) (*Listener, []error) {
	return &Listener{}, []error{errors.New("global hotkeys are not implemented for this operating system")}
}

// Wait returns immediately.
func (l *Listener) Wait() {}
