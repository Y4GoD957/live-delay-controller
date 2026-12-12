//go:build !windows

package desktop

import "errors"

// StreamDeckPlugin is the Stream Deck plugin that ships beside the application.
type StreamDeckPlugin struct{ Path string }

// BundledStreamDeckPlugin finds nothing: the plugin ships with Windows builds.
func BundledStreamDeckPlugin() StreamDeckPlugin { return StreamDeckPlugin{} }

// Bundled is false outside Windows.
func (StreamDeckPlugin) Bundled() bool { return false }

// SoftwareInstalled is false outside Windows.
func (StreamDeckPlugin) SoftwareInstalled() bool { return false }

// Install is not available outside Windows.
func (StreamDeckPlugin) Install() error { return errors.New("only available on Windows") }
