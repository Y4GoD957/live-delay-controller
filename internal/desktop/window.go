package desktop

import (
	"encoding/json"
	"os"
)

// Window describes the application window.
type Window struct {
	Title   string
	URL     string
	DataDir string // browser data of the WebView2 runtime
	// StateFile remembers size, position and compact mode between runs.
	StateFile string
	// MinimizeToTray reports whether minimizing should close the window; the
	// application stays in the tray.
	MinimizeToTray func() bool
	// Closed runs after the user closed the window, not after a minimize.
	Closed func()
	// Key tells the windows of one set of settings from those of another, so
	// that two instances never act on each other's.
	Key string
	// Bare is a window that only shows a page, such as the chat: it is given
	// none of the functions that move or control a window.
	Bare bool
	// OpenChat opens the chat in a window of its own.
	OpenChat func()
}

// Rect is a window rectangle in screen pixels.
type Rect struct {
	X      int32 `json:"x"`
	Y      int32 `json:"y"`
	Width  int32 `json:"width"`
	Height int32 `json:"height"`
}

func (r Rect) empty() bool { return r.Width <= 0 || r.Height <= 0 }

// fit moves and shrinks r until it lies inside area.
func (r Rect) fit(area Rect) Rect {
	r.Width, r.Height = min(r.Width, area.Width), min(r.Height, area.Height)
	r.X = min(max(r.X, area.X), area.X+area.Width-r.Width)
	r.Y = min(max(r.Y, area.Y), area.Y+area.Height-r.Height)
	return r
}

// WindowState is what is remembered about the window.
type WindowState struct {
	Compact bool `json:"compact"`
	OnTop   bool `json:"onTop"` // in any mode, remembered with the window
	Normal  Rect `json:"normal"`
	Small   Rect `json:"small"`
}

// LoadWindowState reads the state file. A missing or damaged file means the
// defaults: it only holds window placement.
func LoadWindowState(path string) WindowState {
	var s WindowState
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &s) != nil {
		return WindowState{}
	}
	return s
}

func (s WindowState) save(path string) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
