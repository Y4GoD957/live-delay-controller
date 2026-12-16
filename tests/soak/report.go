package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Result states of a run.
const (
	statusRunning     = "running"     // also what a killed run leaves behind
	statusPassed      = "passed"      // full duration, no violation
	statusFailed      = "failed"      // at least one violation
	statusInterrupted = "interrupted" // stopped early without violation
)

func verdict(finished bool, stopReason string, violations int) string {
	switch {
	case violations > 0:
		return statusFailed
	case stopReason != "":
		return statusInterrupted
	case !finished:
		return statusRunning
	}
	return statusPassed
}

type sample struct {
	Seconds float64 `json:"seconds"`

	// application
	CPU          float64 `json:"cpuPercent"`
	Goroutines   int     `json:"goroutines"`
	Handles      uint32  `json:"handles"`
	WorkingMB    float64 `json:"workingSetMB"`
	PrivateMB    float64 `json:"privateMB"`
	HeapLiveMB   float64 `json:"heapLiveMB"`
	HeapKeptMB   float64 `json:"heapRetainedMB"`
	GCCycles     uint64  `json:"gcCycles"`
	GCPauseMaxUs uint64  `json:"gcPauseMaxMicros"`
	AllocMBps    float64 `json:"allocMBPerSecond"`
	AllocsPerSec float64 `json:"allocsPerSecond"`
	BufferSec    float64 `json:"bufferSeconds"`
	BufferMB     float64 `json:"bufferMB"`
	Packets      int     `json:"bufferPackets"`
	QueuedMax    int     `json:"queuedMax"` // healthy destinations
	Dropped      uint64  `json:"healthyDropped"`
	Reconnects   int     `json:"reconnects"` // all destinations

	// other processes and the computer
	PublisherMB float64 `json:"publisherPrivateMB"`
	ToolMB      float64 `json:"toolPrivateMB"`
	AvailableMB float64 `json:"availableMB"`
	CommitMB    float64 `json:"commitHeadroomMB"`

	State      string  `json:"state"`
	Protection string  `json:"protection"`
	Requested  float64 `json:"requestedSeconds"`
	Applied    float64 `json:"appliedSeconds"`
	Clamps     uint64  `json:"timelineClamps"`
	Resyncs    uint64  `json:"bufferResyncs"`
	Recoveries uint64  `json:"delayRecoveries"`
	APIMillis  float64 `json:"apiMillis"` // time the application took to report its status
}

const csvHeader = "seconds,cpuPercent,goroutines,handles,workingSetMB,privateMB,heapLiveMB,heapRetainedMB,gcCycles,gcPauseMaxMicros,allocMBps,allocsPerSec,bufferSeconds,bufferMB,bufferPackets,queuedMax,healthyDropped,reconnects,publisherMB,toolMB,availableMB,commitHeadroomMB,state,protection,requested,applied,clamps,resyncs,apiMillis"

func (s sample) csv() string {
	return fmt.Sprintf("%.0f,%.1f,%d,%d,%.1f,%.1f,%.1f,%.1f,%d,%d,%.2f,%.0f,%.1f,%.1f,%d,%d,%d,%d,%.1f,%.1f,%.0f,%.0f,%s,%s,%.0f,%.2f,%d,%d,%.1f",
		s.Seconds, s.CPU, s.Goroutines, s.Handles, s.WorkingMB, s.PrivateMB, s.HeapLiveMB, s.HeapKeptMB,
		s.GCCycles, s.GCPauseMaxUs, s.AllocMBps, s.AllocsPerSec, s.BufferSec, s.BufferMB, s.Packets, s.QueuedMax,
		s.Dropped, s.Reconnects, s.PublisherMB, s.ToolMB, s.AvailableMB, s.CommitMB,
		s.State, s.Protection, s.Requested, s.Applied, s.Clamps, s.Resyncs, s.APIMillis)
}

// trend compares the first and last quarter of a figure.
type trend struct {
	First float64 `json:"firstQuarterMedian"`
	Last  float64 `json:"lastQuarterMedian"`
	Peak  float64 `json:"peak"`
	// PerHour is the slope of a straight line through the samples.
	PerHour float64 `json:"slopePerHour"`
}

func median(values []float64) float64 {
	slices.Sort(values)
	return values[len(values)/2]
}

func trendOf(samples []sample, value func(sample) float64) trend {
	if len(samples) == 0 {
		return trend{}
	}
	var all []float64
	var sx, sy, sxx, sxy float64
	for _, s := range samples {
		x, y := s.Seconds/3600, value(s)
		all = append(all, y)
		sx, sy, sxx, sxy = sx+x, sy+y, sxx+x*x, sxy+x*y
	}
	q := max(len(all)/4, 1)
	t := trend{
		First: median(slices.Clone(all[:q])),
		Last:  median(slices.Clone(all[len(all)-q:])),
		Peak:  slices.Max(all),
	}
	n := float64(len(samples))
	if d := n*sxx - sx*sx; d > 0 {
		t.PerHour = (n*sxy - sx*sy) / d
	}
	return t
}

type summary struct {
	Status      string               `json:"status"`
	StopReason  string               `json:"stopReason,omitempty"`
	Planned     string               `json:"plannedDuration"`
	Sampled     string               `json:"sampledDuration"`
	Settings    options              `json:"settings"`
	Machine     system               `json:"machineAtStart"`
	Expected    estimate             `json:"expectedMemory"`
	SteadyAfter float64              `json:"steadyStateAfterSeconds"`
	Trends      map[string]trend     `json:"trends"` // after the buffer filled
	Sinks       map[string]sinkStats `json:"destinations"`
	Cycles      int                  `json:"completeScenarioCycles"`
	Clamps      uint64               `json:"timelineClamps"`
	Resyncs     uint64               `json:"bufferResyncs"`
	Recoveries  uint64               `json:"delayRecoveries"`
	Violations  []string             `json:"violations"`
	Trace       *traceSummary        `json:"trace,omitempty"`

	// Commit is the source revision recorded in the tested executable.
	Commit       string   `json:"testedCommit"`
	Evidence     evidence `json:"evidence"`
	PrivateMB    span     `json:"privateMB"` // whole run
	CPU          load     `json:"cpuPercentOfOneProcessor"`
	BufferPeakMB float64  `json:"bufferPeakMB"`
	QueuedPeak   int      `json:"healthyQueuePeak"`

	Version     string      `json:"testedVersion"`
	Harness     string      `json:"harnessCommit"`
	Host        environment `json:"environment"`
	MaxBufferMB int         `json:"configuredBufferLimitMB"`
}

var figures = []struct {
	name  string
	value func(sample) float64
}{
	{"cpuPercent", func(s sample) float64 { return s.CPU }},
	{"privateMB", func(s sample) float64 { return s.PrivateMB }},
	{"bufferMB", func(s sample) float64 { return s.BufferMB }},
	// what is not compressed media: growth here is unexpected
	{"overheadMB", func(s sample) float64 { return s.PrivateMB - s.BufferMB }},
	{"workingSetMB", func(s sample) float64 { return s.WorkingMB }},
	{"heapLiveMB", func(s sample) float64 { return s.HeapLiveMB }},
	{"goroutines", func(s sample) float64 { return float64(s.Goroutines) }},
	{"handles", func(s sample) float64 { return float64(s.Handles) }},
	{"queuedMax", func(s sample) float64 { return float64(s.QueuedMax) }},
	{"publisherMB", func(s sample) float64 { return s.PublisherMB }},
	{"toolMB", func(s sample) float64 { return s.ToolMB }},
	{"availableMB", func(s sample) float64 { return s.AvailableMB }},
	{"commitHeadroomMB", func(s sample) float64 { return s.CommitMB }},
	{"apiMillis", func(s sample) float64 { return s.APIMillis }},
}

// steady returns the samples taken once the buffer had filled, or all of them if
// it never did.
func steady(samples []sample, after float64) []sample {
	if i := slices.IndexFunc(samples, func(s sample) bool { return s.Seconds >= after }); i >= 0 {
		return samples[i:]
	}
	return samples
}

// write stores summary.json and summary.md.
func (s summary) write(dir string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "summary.json"), data, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "summary.md"), []byte(s.markdown()), 0o600)
}

func (s summary) markdown() string {
	var md strings.Builder
	fmt.Fprintf(&md, "# Soak run: %s\n\n", strings.ToUpper(s.Status))
	if s.StopReason != "" {
		fmt.Fprintf(&md, "**Stopped early:** %s\n\n", s.StopReason)
	}
	o := s.Settings
	fmt.Fprintf(&md, "- Duration: %s of %s planned\n- Video: %s@%d, %s, %d destinations\n- Delays: %v s, maximum %d s, step %s, faults %t\n- Complete scenario cycles: %d\n- Timeline repairs: %d clamps, %d resyncs\n- Jumps back to the requested delay after late media: %d\n- Computer at start: %.0f MB RAM, %.0f available, %.0f commit headroom\n- Expected memory: buffer %.0f MB, application %.0f MB\n",
		s.Sampled, s.Planned, o.Size, o.FPS, o.Bitrate, o.Destinations, o.Delays, o.MaxDelay, o.Step, o.Faults,
		s.Cycles, s.Clamps, s.Resyncs, s.Recoveries, s.Machine.TotalMB, s.Machine.AvailableMB, s.Machine.CommitHeadroomMB,
		s.Expected.BufferMB, s.Expected.EngineMB)
	e := s.Evidence
	fmt.Fprintf(&md, "- Tested commit: %s\n- Delay commands: %d, of which %d checked and confirmed applied\n- Publisher: %d disconnections confirmed, %d reconnections confirmed\n- Injected destination failures: %d, recovered: %d\n- Unexpected reconnections of healthy destinations: %d; packets they lost: %d\n- Decoder: %d frames decoded, %d error lines\n- Application private memory: %.1f MB first, %.1f MB last, %.1f MB peak; buffer peak %.1f MB\n- Application CPU: %.1f %% mean, %.1f %% peak of one processor; healthy queue peak %d\n",
		s.Commit, e.DelayCommands, e.Confirmed, e.PublisherDisconnects, e.PublisherReconnects, e.Failures, e.Recoveries,
		e.UnexpectedReconnects, e.HealthyDropped, e.DecodedFrames, e.DecoderErrors,
		s.PrivateMB.First, s.PrivateMB.Last, s.PrivateMB.Peak, s.BufferPeakMB, s.CPU.Mean, s.CPU.Peak, s.QueuedPeak)

	fmt.Fprintf(&md, "- Tested version: %s; harness commit: %s\n- Environment: %s, %d logical processors, GitHub runner image: %s\n- Buffer limit: %d MB; packets dropped on all destinations: %d\n- Protection held again after the publisher returned: %d times\n",
		s.Version, s.Harness, s.Host.OS, s.Host.Processors, cmp.Or(s.Host.Runner, "none (not a runner)"), s.MaxBufferMB, e.AllDropped, e.ProtectionRecovered)

	md.WriteString("\n| Destination | Sessions | Packets | DTS violations | Off frame grid | Shared frame slots | Worst A/V gap | Pacing drift |\n|---|---|---|---|---|---|---|---|\n")
	names := make([]string, 0, len(s.Sinks))
	for name := range s.Sinks {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		k := s.Sinks[name]
		fmt.Fprintf(&md, "| %s | %d | %d | %d | %d | %d | %d ms | %d ms |\n", name, k.Sessions, k.Packets, k.Backwards, k.OffGrid, k.SharedSlots, k.MaxSkewMS, k.DriftMS)
	}

	fmt.Fprintf(&md, "\nFigures after %.0f s (buffer filled):\n\n| Figure | First quarter | Last quarter | Peak | Slope per hour |\n|---|---|---|---|---|\n", s.SteadyAfter)
	for _, f := range figures {
		t := s.Trends[f.name]
		fmt.Fprintf(&md, "| %s | %.1f | %.1f | %.1f | %+.1f |\n", f.name, t.First, t.Last, t.Peak, t.PerHour)
	}
	md.WriteString("\nCPU is percent of one logical processor. Slopes from short runs are noise.\nPacket loss is only approximated by latency, stalls, throttling and resets.\n")
	if len(s.Violations) > 0 {
		md.WriteString("\n## Violations\n\n")
		for _, v := range s.Violations {
			md.WriteString("- " + v + "\n")
		}
	}
	return md.String()
}
