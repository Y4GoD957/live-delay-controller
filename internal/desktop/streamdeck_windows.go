package desktop

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// StreamDeckPlugin is the Stream Deck plugin that ships beside the application.
type StreamDeckPlugin struct{ Path string }

// BundledStreamDeckPlugin looks for it in the folder of the executable.
func BundledStreamDeckPlugin() StreamDeckPlugin {
	exe, err := os.Executable()
	if err != nil {
		return StreamDeckPlugin{}
	}
	return StreamDeckPlugin{Path: filepath.Join(filepath.Dir(exe), "streamdeck", "LiveDelayController.streamDeckPlugin")}
}

// Bundled reports whether this copy of the application came with the plugin.
func (p StreamDeckPlugin) Bundled() bool {
	info, err := os.Stat(p.Path)
	return err == nil && info.Mode().IsRegular()
}

// SoftwareInstalled reports whether Windows knows a program that opens plugin
// files, which is how the Stream Deck application registers itself.
func (p StreamDeckPlugin) SoftwareInstalled() bool {
	key, err := registry.OpenKey(registry.CLASSES_ROOT, ".streamDeckPlugin", registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	_ = key.Close()
	return true
}

// Install hands the plugin file to the Stream Deck application, which asks the
// user before installing it.
func (p StreamDeckPlugin) Install() error {
	if !p.Bundled() {
		return errors.New("this copy of the application does not include the plugin")
	}
	if !p.SoftwareInstalled() {
		return errors.New("the Stream Deck application was not found on this computer")
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(p.Path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}
