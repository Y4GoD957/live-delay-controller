package control

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"runtime"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/obs"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
	"github.com/Y4GoD957/live-delay-controller/internal/sysstats"
)

// DelayStatus is the delay engine state as exposed to clients.
type DelayStatus struct {
	State            string  `json:"state"`
	RequestedSeconds float64 `json:"requestedSeconds"`
	AppliedSeconds   float64 `json:"appliedSeconds"`
	Progress         float64 `json:"progress"`
	RemainingSeconds float64 `json:"remainingSeconds"`
	MaxSeconds       float64 `json:"maxSeconds"`
	DefaultSeconds   float64 `json:"defaultSeconds"`
	Warning          string  `json:"warning,omitempty"`

	// Protection is disabled, arming, protected, transitioning, degraded or error.
	Protection        string  `json:"protection"`
	ProtectionSeconds float64 `json:"protectionSeconds"` // configured default
	Covering          bool    `json:"covering"`          // transition screen on air
	// Exposed: the gameplay being sent is younger than requested (or live).
	Exposed bool `json:"exposed"`
	// Receiving: outputs run and every enabled platform is connected.
	Receiving bool `json:"receiving"`
}

// BufferStatus describes buffer occupancy.
type BufferStatus struct {
	Seconds     float64 `json:"seconds"`
	Bytes       int64   `json:"bytes"`
	MaxBytes    int64   `json:"maxBytes"`
	Packets     int     `json:"packets"`
	ByteLimited bool    `json:"byteLimited"`
}

// IngestStatus describes the connection from OBS.
type IngestStatus struct {
	Publishing    bool    `json:"publishing"`
	UptimeSeconds float64 `json:"uptimeSeconds"`
	BitrateBps    float64 `json:"bitrateBps"`
	Server        string  `json:"server"` // URL to configure in OBS
	LastError     string  `json:"lastError,omitempty"`
	// KeyframeSeconds is the measured keyframe interval; 0 while unknown.
	KeyframeSeconds float64 `json:"keyframeSeconds"`
}

// PlatformStatus is a platform and its output. It never includes the key.
type PlatformStatus struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	URL          string `json:"url"`
	Enabled      bool   `json:"enabled"`
	Vertical     bool   `json:"vertical,omitempty"`
	HasStreamKey bool   `json:"hasStreamKey"`
	// Revision is what a change to this destination is made from (see Revision).
	Revision      string  `json:"revision"`
	State         string  `json:"state"`
	UptimeSeconds float64 `json:"uptimeSeconds"`
	Connections   int     `json:"connections"`
	BytesSent     uint64  `json:"bytesSent"`
	BitrateBps    float64 `json:"bitrateBps"`
	Queued        int     `json:"queued"`
	Dropped       uint64  `json:"dropped"`
	LastError     string  `json:"lastError,omitempty"`
}

// Metrics reports the resources used by this process. No GPU is used.
type Metrics struct {
	CPUPercent     float64 `json:"cpuPercent"` // 100 is one logical processor
	LogicalCPUs    int     `json:"logicalCpus"`
	MemoryBytes    uint64  `json:"memoryBytes"`
	IngestBps      float64 `json:"ingestBps"`
	OutgoingBps    float64 `json:"outgoingBps"`
	TimelineClamps uint64  `json:"timelineClamps"`
	BufferResyncs  uint64  `json:"bufferResyncs"`
	Recoveries     uint64  `json:"delayRecoveries"` // jumps back after late media was held
	Goroutines     int     `json:"goroutines"`      // for leak monitoring
	UptimeSeconds  float64 `json:"uptimeSeconds"`   // of the engine

	// MemoryBytes above is the working set.
	PeakMemoryBytes     uint64           `json:"peakMemoryBytes"`
	PrivateBytes        uint64           `json:"privateBytes"`
	AllocBytesPerSecond float64          `json:"allocBytesPerSecond"`
	AllocsPerSecond     float64          `json:"allocsPerSecond"`
	Runtime             sysstats.Runtime `json:"runtime"`
}

// VerticalStatus is the second video input.
type VerticalStatus struct {
	Publishing bool   `json:"publishing"`
	Server     string `json:"server"` // where the other canvas is sent
	LastError  string `json:"lastError,omitempty"`
}

func (c *Controller) vertical() *VerticalStatus {
	lane := c.pipeline.Second
	if lane == nil {
		return nil
	}
	c.mu.Lock()
	server := "rtmp://" + c.cfg.Vertical.Address + "/" + c.cfg.IngestApp
	c.mu.Unlock()
	s := lane.Ingest.Status()
	return &VerticalStatus{Publishing: s.Publishing, Server: server, LastError: s.LastError}
}

// Status is the complete dashboard snapshot.
type Status struct {
	Delay          DelayStatus      `json:"delay"`
	Buffer         BufferStatus     `json:"buffer"`
	Ingest         IngestStatus     `json:"ingest"`
	OutputsRunning bool             `json:"outputsRunning"`
	OutputsHeld    bool             `json:"outputsHeld"` // stopped on purpose
	Platforms      []PlatformStatus `json:"platforms"`
	// Vertical is the second video input, absent while it is off.
	Vertical *VerticalStatus `json:"vertical,omitempty"`
	Metrics  Metrics         `json:"metrics"`
	OBS      obs.Status      `json:"obs"`
	// SettingsRevision changes when the settings do, however they were changed.
	SettingsRevision string `json:"settingsRevision"`
	// Window is a command waiting for the open window (see WindowCommand).
	Window *WindowCommand `json:"windowCommand,omitempty"`
}

// Delay returns the delay engine state.
func (c *Controller) Delay() DelayStatus {
	s := c.pipeline.Engine.Status(time.Now())

	c.mu.Lock()
	def, protect := c.cfg.DefaultDelaySeconds, c.cfg.ProtectionDelaySeconds
	enabled := 0
	for _, p := range c.cfg.Platforms {
		if p.Enabled {
			enabled++
		}
	}
	c.mu.Unlock()

	connected := 0
	for _, o := range c.pipeline.Outputs.Statuses() {
		if o.State == output.StateConnected {
			connected++
		}
	}
	protection := s.Protection
	running := c.pipeline.Outputs.Running()
	if protection == delay.ProtectionProtected && running && connected < enabled {
		protection = delay.ProtectionDegraded
	}

	return DelayStatus{
		State:            string(s.State),
		RequestedSeconds: s.Requested.Seconds(),
		AppliedSeconds:   s.Applied.Seconds(),
		Progress:         s.Progress,
		RemainingSeconds: s.Remaining.Seconds(),
		MaxSeconds:       c.pipeline.Engine.MaxDelay().Seconds(),
		DefaultSeconds:   float64(def),
		Warning:          s.Warning,

		Protection:        string(protection),
		ProtectionSeconds: float64(protect),
		Covering:          s.Covering,
		Exposed:           s.Exposed,
		Receiving:         running && enabled > 0 && connected == enabled,
	}
}

// Buffer returns buffer occupancy.
func (c *Controller) Buffer() BufferStatus {
	s := c.pipeline.Buffer.Stats()
	return BufferStatus{
		Seconds:     s.Duration.Seconds(),
		Bytes:       s.Bytes,
		MaxBytes:    s.MaxBytes,
		Packets:     s.Packets,
		ByteLimited: s.ByteLimited,
	}
}

// PlatformStatuses returns every platform with its output state.
func (c *Controller) PlatformStatuses() []PlatformStatus {
	outputs := map[string]int{}
	statuses := c.pipeline.Outputs.Statuses()
	for i, s := range statuses {
		outputs[s.ID] = i
	}

	platforms := c.Platforms()
	result := make([]PlatformStatus, 0, len(platforms))
	for _, p := range platforms {
		ps := PlatformStatus{
			ID: p.ID, Name: p.Name, URL: p.URL, Enabled: p.Enabled,
			HasStreamKey: c.HasStreamKey(p.ID),
			Vertical:     p.Vertical,
			Revision:     Revision(p),
			State:        "stopped",
		}
		if i, ok := outputs[p.ID]; ok {
			s := statuses[i]
			ps.State = string(s.State)
			ps.Connections = s.Connections
			ps.BytesSent = s.BytesSent
			ps.BitrateBps = s.BitrateBps
			ps.Queued = s.Queued
			ps.Dropped = s.Dropped
			ps.LastError = s.LastError
			if !s.ConnectedSince.IsZero() {
				ps.UptimeSeconds = time.Since(s.ConnectedSince).Seconds()
			}
		}
		result = append(result, ps)
	}
	return result
}

// Metrics returns the latest resource and throughput figures.
func (c *Controller) Metrics() Metrics {
	engine := c.pipeline.Engine.Status(time.Now())
	var out float64
	for _, s := range c.pipeline.Outputs.Statuses() {
		out += s.BitrateBps
	}

	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	return Metrics{
		CPUPercent:     c.stats.cpuPercent,
		LogicalCPUs:    runtime.NumCPU(),
		MemoryBytes:    c.stats.memory.WorkingSet,
		IngestBps:      c.stats.ingestBps,
		OutgoingBps:    out,
		TimelineClamps: engine.Clamps,
		BufferResyncs:  engine.Resyncs,
		Recoveries:     engine.Recoveries,
		Goroutines:     runtime.NumGoroutine(),
		UptimeSeconds:  time.Since(c.started).Seconds(),

		PeakMemoryBytes:     c.stats.memory.PeakWorkingSet,
		PrivateBytes:        c.stats.memory.Private,
		AllocBytesPerSecond: c.stats.allocRate,
		AllocsPerSecond:     c.stats.objectRate,
		Runtime:             c.stats.runtime,
	}
}

// Status returns everything at once.
func (c *Controller) Status() Status {
	ingest := c.pipeline.Ingest.Status()
	metrics := c.Metrics()

	c.mu.Lock()
	server := "rtmp://" + c.cfg.IngestAddress + "/" + c.cfg.IngestApp
	c.mu.Unlock()

	is := IngestStatus{
		Publishing: ingest.Publishing,
		BitrateBps: metrics.IngestBps,
		Server:     server,
		LastError:  ingest.LastError,
	}
	if ingest.Publishing {
		is.UptimeSeconds = time.Since(ingest.Since).Seconds()
		is.KeyframeSeconds = ingest.KeyframeInterval.Seconds()
	}

	return Status{
		Vertical:       c.vertical(),
		Delay:          c.Delay(),
		Buffer:         c.Buffer(),
		Ingest:         is,
		OutputsRunning: c.pipeline.Outputs.Running(),
		OutputsHeld:    c.outputsHeld(),
		Platforms:      c.PlatformStatuses(),
		Metrics:        metrics,
		OBS:            c.obs.Status(),

		SettingsRevision: c.SettingsRevision(),
	}
}

// SettingsRevision identifies the settings as they are now.
func (c *Controller) SettingsRevision() string {
	c.mu.Lock()
	settings, _ := json.Marshal(c.cfg) // plain values: it cannot fail
	c.mu.Unlock()
	revision := sha256.Sum256(settings)
	return hex.EncodeToString(revision[:8])
}
