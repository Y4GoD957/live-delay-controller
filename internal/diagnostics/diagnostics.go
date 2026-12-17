// Package diagnostics turns what is known about the application and the computer
// into checks a user can act on, and into a report that is safe to share. It
// contacts nothing and sends nothing.
package diagnostics

import (
	"fmt"
	"strings"
)

// State of a check.
type State string

// The possible states.
const (
	OK      State = "ok"
	Info    State = "info" // nothing is wrong, but nothing is happening either
	Warning State = "warning"
	Problem State = "problem"
)

// Check is one finding. The interface explains ID and Code in its language,
// filling in Values.
type Check struct {
	ID     string            `json:"id"`
	State  State             `json:"state"`
	Code   string            `json:"code"`
	Values map[string]string `json:"values,omitempty"`
}

// Destination is what matters about a platform here.
type Destination struct {
	Enabled   bool
	HasKey    bool
	State     string
	LastError string
	Vertical  bool // takes the second video
}

// Facts is everything the checks are made from.
type Facts struct {
	Version string

	OBSFound, OBSWebSocketEnabled, OBSConnected bool
	OBSVersion, OBSError                        string
	OBSStreamDelay                              bool
	// OBSStreaming is OBS's own streaming; OBSOtherOutputs are the further
	// outputs that send around this application.
	OBSStreaming    bool
	OBSOtherOutputs []string

	Publishing      bool
	IngestAddress   string
	IngestError     string
	KeyframeSeconds float64

	// VerticalServer is where the second video is sent, "" when that input is off.
	VerticalServer     string
	VerticalPublishing bool
	VerticalError      string

	BufferByteLimited bool
	BufferMaxBytes    uint64
	FreeMemory        uint64 // 0 when unknown
	FreeDisk          uint64 // 0 when unknown

	WebView        string // version, "" when missing
	CredentialsErr error
	Destinations   []Destination
	// HotkeysOff: this run registers none. GlobalShortcuts counts the active
	// ones meant to work outside the window.
	HotkeysOff      bool
	GlobalShortcuts int
	HotkeyProblems  []string
}

const (
	// longer keyframe intervals make delay changes visibly late
	longKeyframes = 4.5
	lowDisk       = 500 << 20
)

// Run evaluates the checks.
func Run(f Facts) []Check {
	var out []Check
	add := func(id string, state State, code string, values ...string) {
		c := Check{ID: id, State: state, Code: code}
		if len(values) > 0 {
			c.Values = map[string]string{}
			for i := 0; i+1 < len(values); i += 2 {
				c.Values[values[i]] = values[i+1]
			}
		}
		out = append(out, c)
	}

	add("version", Info, "installed", "version", f.Version)

	if f.OBSFound {
		add("obs", OK, "found")
	} else {
		add("obs", Warning, "notFound")
	}
	switch {
	case !f.OBSWebSocketEnabled:
		add("websocket", Info, "off")
	case f.OBSConnected:
		add("websocket", OK, "connected", "version", f.OBSVersion)
	default:
		add("websocket", Warning, "failing", "error", f.OBSError)
	}

	if f.OBSConnected && f.OBSStreamDelay {
		add("obsDelay", Warning, "on")
	}
	switch {
	case !f.OBSConnected:
	case len(f.OBSOtherOutputs) > 0:
		add("obsOutputs", Problem, "bypass", "names", strings.Join(f.OBSOtherOutputs, ", "))
	case f.OBSStreaming && !f.Publishing:
		add("obsOutputs", Problem, "elsewhere")
	}

	if f.Publishing {
		add("port", OK, "connected", "address", f.IngestAddress)
	} else {
		add("port", OK, "listening", "address", f.IngestAddress)
	}
	switch {
	case f.Publishing:
		add("ingest", OK, "receiving")
	case f.IngestError != "":
		add("ingest", Problem, "rejected", "error", f.IngestError)
	default:
		add("ingest", Info, "waiting", "address", f.IngestAddress)
	}
	if f.Publishing && f.KeyframeSeconds > 0 {
		seconds := fmt.Sprintf("%.1f", f.KeyframeSeconds)
		if f.KeyframeSeconds > longKeyframes {
			add("keyframes", Warning, "long", "seconds", seconds)
		} else {
			add("keyframes", OK, "good", "seconds", seconds)
		}
	}

	vertical := 0
	for _, d := range f.Destinations {
		if d.Enabled && d.Vertical {
			vertical++
		}
	}
	switch {
	case f.VerticalServer == "":
		if vertical > 0 {
			add("vertical", Warning, "off", "count", fmt.Sprint(vertical))
		}
	case f.VerticalError != "" && !f.VerticalPublishing:
		add("vertical", Problem, "rejected", "error", f.VerticalError)
	case vertical == 0:
		add("vertical", Warning, "unused")
	case f.VerticalPublishing:
		add("vertical", OK, "receiving")
	default:
		add("vertical", Info, "waiting", "address", f.VerticalServer)
	}

	if f.BufferByteLimited {
		add("buffer", Warning, "full", "megabytes", megabytes(f.BufferMaxBytes))
	} else {
		add("buffer", OK, "fits", "megabytes", megabytes(f.BufferMaxBytes))
	}
	switch {
	case f.FreeMemory == 0:
	case f.FreeMemory < f.BufferMaxBytes:
		add("memory", Warning, "low", "free", megabytes(f.FreeMemory), "buffer", megabytes(f.BufferMaxBytes))
	default:
		add("memory", OK, "enough", "free", megabytes(f.FreeMemory))
	}
	switch {
	case f.FreeDisk == 0:
	case f.FreeDisk < lowDisk:
		add("disk", Warning, "low", "free", megabytes(f.FreeDisk))
	default:
		add("disk", OK, "enough", "free", megabytes(f.FreeDisk))
	}

	if f.WebView != "" {
		add("webview", OK, "found", "version", f.WebView)
	} else {
		add("webview", Warning, "missing")
	}
	add("api", OK, "running")
	if f.CredentialsErr != nil {
		add("credentials", Problem, "unavailable", "error", f.CredentialsErr.Error())
	} else {
		add("credentials", OK, "available")
	}

	enabled, noKey, failing, reason := 0, 0, 0, ""
	for _, d := range f.Destinations {
		if !d.Enabled {
			continue
		}
		enabled++
		if !d.HasKey {
			noKey++
		}
		if d.State == "failed" || d.State == "retrying" {
			failing++
			reason = d.LastError
		}
	}
	count := fmt.Sprint(enabled)
	switch {
	case enabled == 0:
		add("destinations", Warning, "none")
	case failing > 0:
		add("destinations", Problem, "failing", "count", fmt.Sprint(failing), "error", reason)
	case noKey > 0:
		add("destinations", Warning, "noKey", "count", fmt.Sprint(noKey))
	default:
		add("destinations", OK, "ready", "count", count)
	}

	switch {
	case f.HotkeysOff:
		add("hotkeys", OK, "off")
	case len(f.HotkeyProblems) > 0:
		add("hotkeys", Warning, "taken", "keys", strings.Join(f.HotkeyProblems, ", "))
	case f.GlobalShortcuts == 0:
		add("hotkeys", OK, "noGlobal")
	default:
		add("hotkeys", OK, "registered")
	}
	return out
}

func megabytes(n uint64) string { return fmt.Sprint(n >> 20) }
