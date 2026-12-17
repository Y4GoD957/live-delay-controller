//go:build !windows

package desktop

import (
	"context"
	"errors"
	"image/color"
)

var errUnsupported = errors.New("desktop integration is only available on Windows")

// ErrNoWebView means no native window can be shown.
var ErrNoWebView = errUnsupported

// Instance always succeeds where single instance protection is unavailable.
func Instance(string) (func(), bool, error) { return func() {}, true, nil }

// Marker does nothing here.
func Marker(string) (func(), error) { return func() {}, nil }

// Confirm cannot ask here and answers no.
func Confirm(string, string) bool { return false }

// Alert does nothing here.
func Alert(string, string) {}

// Choose cannot ask here and cancels.
func Choose(string, string) Answer { return Cancel }

// SystemVersion is unknown here.
func SystemVersion() string { return "" }

// WebViewVersion finds no runtime here.
func WebViewVersion() string { return "" }

// Beep does nothing here.
func Beep() {}

// Autostart is unsupported here.
type Autostart struct {
	Name string
	Args []string
}

// Enabled reports false.
func (Autostart) Enabled() (bool, error) { return false, nil }

// Set fails.
func (Autostart) Set(bool) error { return errUnsupported }

// Tray is unsupported here.
type Tray struct {
	State func() (string, color.RGBA)
	Menu  func() []MenuItem
	Quit  func()
}

// Notify does nothing here.
func (*Tray) Notify(string, string) {}

// Run fails.
func (*Tray) Run(context.Context) error { return errUnsupported }

// Run fails.
func (Window) Run() error { return errUnsupported }

// FocusWindow reports false.
func FocusWindow(string, string) bool { return false }

// WindowOpen reports whether the application window exists.
func WindowOpen(string, string) bool { return false }

// CloseWindow does nothing here.
func CloseWindow(string, string) {}

// Focus is not implemented outside Windows.
func Focus() (title, screen string) { return "", "" }

// FindOBS finds nothing here.
func FindOBS() string { return "" }
