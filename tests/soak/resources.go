package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type usage struct {
	WorkingSet, Private uint64
	Handles             uint32
	CPU                 time.Duration
}

type system struct {
	TotalMB          float64 `json:"totalMB"`
	AvailableMB      float64 `json:"availableMB"`
	CommitLimitMB    float64 `json:"commitLimitMB"`
	CommitHeadroomMB float64 `json:"commitHeadroomMB"`
}

func mb(bytes uint64) float64 { return float64(bytes) / (1 << 20) }

// limits are the safety thresholds that end a run.
type limits struct {
	MinAvailableMB float64 `json:"minAvailableMB"`
	MinCommitMB    float64 `json:"minCommitHeadroomMB"`
	MaxEngineMB    float64 `json:"maxEngineMB"` // private memory of the application
}

// estimate is the memory a run is expected to need.
type estimate struct {
	BufferMB    float64 `json:"compressedBufferMB"`
	EngineMB    float64 `json:"engineMB"`
	PublisherMB float64 `json:"publisherMB"`
	ToolMB      float64 `json:"toolMB"`
	DecoderMB   float64 `json:"decoderMB"`
}

func (e estimate) total() float64 { return e.EngineMB + e.PublisherMB + e.ToolMB + e.DecoderMB }

// parseBitrate reads values such as "6M", "800k" or "6000000".
func parseBitrate(s string) (float64, error) {
	scale := 1.0
	switch {
	case strings.HasSuffix(s, "M"):
		scale, s = 1e6, strings.TrimSuffix(s, "M")
	case strings.HasSuffix(s, "k"):
		scale, s = 1e3, strings.TrimSuffix(s, "k")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("bad bit rate %q", s)
	}
	return v * scale, nil
}

const audioBps = 160e3

// estimateMemory predicts memory use. The engine factor and base come from
// measured runs (docs/stability.md); the publisher figure is a round allowance
// for FFmpeg, larger for larger pictures.
func estimateMemory(videoBps float64, width, height int, maxDelay time.Duration) estimate {
	buffer := (videoBps + audioBps) * maxDelay.Seconds() / 8 / (1 << 20)
	return estimate{
		BufferMB:    buffer,
		EngineMB:    buffer*1.35 + 120,
		PublisherMB: 150 + float64(width*height)/(1920*1080)*250,
		ToolMB:      60,
		DecoderMB:   80 + float64(width*height)/(1920*1080)*200,
	}
}

// preflight returns the reasons not to start, if any.
func preflight(s system, diskMB float64, need estimate, l limits, programs []string) []string {
	var problems []string
	if want := need.total() + l.MinAvailableMB; s.AvailableMB < want {
		problems = append(problems, fmt.Sprintf("available RAM %.0f MB, need %.0f MB (test %.0f + reserve %.0f)",
			s.AvailableMB, want, need.total(), l.MinAvailableMB))
	}
	if want := need.total() + l.MinCommitMB; s.CommitHeadroomMB < want {
		problems = append(problems, fmt.Sprintf("commit headroom %.0f MB, need %.0f MB", s.CommitHeadroomMB, want))
	}
	if diskMB < 500 {
		problems = append(problems, fmt.Sprintf("only %.0f MB of free disk space", diskMB))
	}
	if len(programs) > 0 {
		problems = append(problems, fmt.Sprintf("%s is running: a broadcast may be in progress (-allow-running to override)",
			strings.Join(programs, " and ")))
	}
	return problems
}

// guard returns why a run must stop now, or "".
func guard(s system, engineMB float64, l limits) string {
	switch {
	case s.AvailableMB < l.MinAvailableMB:
		return fmt.Sprintf("available RAM fell to %.0f MB (limit %.0f MB)", s.AvailableMB, l.MinAvailableMB)
	case s.CommitHeadroomMB < l.MinCommitMB:
		return fmt.Sprintf("commit headroom fell to %.0f MB (limit %.0f MB)", s.CommitHeadroomMB, l.MinCommitMB)
	case l.MaxEngineMB > 0 && engineMB > l.MaxEngineMB:
		return fmt.Sprintf("the application reached %.0f MB of private memory (limit %.0f MB)", engineMB, l.MaxEngineMB)
	}
	return ""
}
