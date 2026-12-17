package control

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// IntegrationVersion is the version of the state contract integrations read.
const IntegrationVersion = 1

// Modes a control surface shows. "protected" is only reported while the minimum
// protected delay is actually enforced.
const (
	ModeOffline   = "offline"
	ModeLive      = "live"
	ModeDelayed   = "delayed"
	ModeArming    = "arming"
	ModeProtected = "protected"
	ModeDegraded  = "degraded"
	ModeError     = "error"
)

// Destination is the health of one output, without its address.
type Destination struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	State   string `json:"state"`
}

// IntegrationState is what a control surface or automation tool follows. It
// holds no address, key or chat content, and only values that change when
// something happened, so that its revision is stable.
type IntegrationState struct {
	Version          int     `json:"version"`
	Mode             string  `json:"mode"`
	RequestedSeconds float64 `json:"requestedSeconds"`
	Protection       string  `json:"protection"`
	Covering         bool    `json:"covering"`
	OBSVideo         bool    `json:"obsVideo"` // video is arriving
	OBSConnected     bool    `json:"obsConnected"`
	Broadcasting     bool    `json:"broadcasting"`
	// BypassOutputs counts OBS outputs that send video around this application.
	BypassOutputs int           `json:"bypassOutputs"`
	Destinations  []Destination `json:"destinations"`
	Presets       []PresetView  `json:"presets"`
}

func modeOf(d DelayStatus, publishing bool) string {
	// no video coming in or going out: nothing is delayed or protected on air
	if d.State == "idle" && !publishing && !d.Covering && d.Protection != "error" && d.Protection != "degraded" {
		return ModeOffline
	}
	switch d.Protection {
	case "protected":
		return ModeProtected
	case "arming", "transitioning":
		return ModeArming
	case "degraded":
		return ModeDegraded
	case "error":
		return ModeError
	}
	switch {
	case d.State == "error":
		return ModeError
	case !publishing && !d.Covering && d.State != "delayed":
		return ModeOffline
	case d.RequestedSeconds > 0:
		return ModeDelayed
	case d.State == "idle":
		return ModeOffline
	}
	return ModeLive
}

// State returns the integration view and its revision.
func (c *Controller) State() (IntegrationState, string) {
	d := c.Delay()
	publishing := c.pipeline.Ingest.Status().Publishing
	s := IntegrationState{
		Version: IntegrationVersion, Mode: modeOf(d, publishing), RequestedSeconds: d.RequestedSeconds,
		Protection: d.Protection, Covering: d.Covering, OBSVideo: publishing,
		OBSConnected: c.obs.Status().Connected, Broadcasting: c.Broadcasting(),
		Destinations: []Destination{}, Presets: c.Presets(),
	}
	s.BypassOutputs = len(c.obs.Status().OtherOutputs)
	// never report protection as complete while video leaves around it
	if s.BypassOutputs > 0 && s.Mode == ModeProtected {
		s.Mode = ModeDegraded
	}
	for _, p := range c.PlatformStatuses() {
		s.Destinations = append(s.Destinations, Destination{ID: p.ID, Name: p.Name, Enabled: p.Enabled, State: p.State})
	}
	data, _ := json.Marshal(s) // plain values: it cannot fail
	sum := sha256.Sum256(data)
	return s, hex.EncodeToString(sum[:8])
}
