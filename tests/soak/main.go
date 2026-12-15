// Command soak runs the application for a long time against local servers,
// changing the delay and injecting failures, and records what happened.
//
//	go build -o bin/ldc-soak.exe ./cmd/ldc
//	go run ./tests/soak -bin bin/ldc-soak.exe -duration 1h -out soak-1h
//
// Nothing leaves this computer. It needs FFmpeg. It stops itself when memory
// runs short; create a file named "stop" in the output directory to end it
// early. See docs/stability.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type options struct {
	Bin          string        `json:"-"`
	Out          string        `json:"-"`
	Duration     time.Duration `json:"-"`
	Delays       []int         `json:"delaysSeconds"`
	MaxDelay     int           `json:"maxDelaySeconds"`
	Step         string        `json:"step"`
	StepLength   time.Duration `json:"-"`
	Size         string        `json:"size"`
	Width        int           `json:"-"`
	Height       int           `json:"-"`
	FPS          int           `json:"fps"`
	Bitrate      string        `json:"videoBitrate"`
	VideoBps     float64       `json:"-"`
	Destinations int           `json:"destinations"`
	Faults       bool          `json:"faults"`
	Restart      bool          `json:"restartAtEnd"`
	Limits       limits        `json:"limits"`
	AllowRunning bool          `json:"-"`
	Decode       bool          `json:"decoderDestination"`
	Trace        bool          `json:"trace"`
	KeepAwake    bool          `json:"keepAwake"`
}

func parseOptions(args []string) (o options, check, cleanup bool, err error) {
	f := flag.NewFlagSet("soak", flag.ContinueOnError)
	f.StringVar(&o.Bin, "bin", "bin/ldc.exe", "application to test")
	f.StringVar(&o.Out, "out", "soak-results", "directory for the results")
	f.DurationVar(&o.Duration, "duration", 30*time.Minute, "how long to run")
	delays := f.String("delays", "30,60,120", "delays to cycle through, in seconds")
	f.IntVar(&o.MaxDelay, "max-delay", 0, "buffer capacity in seconds (default: the longest delay)")
	f.DurationVar(&o.StepLength, "step", time.Minute, "pause between changes and injected events")
	f.StringVar(&o.Size, "size", "1280x720", "published resolution")
	f.IntVar(&o.FPS, "fps", 60, "published frame rate")
	f.StringVar(&o.Bitrate, "bitrate", "6M", "published video bit rate")
	f.IntVar(&o.Destinations, "destinations", 3, "number of destinations; with faults, at least 3")
	f.BoolVar(&o.Faults, "faults", true, "inject destination and network failures")
	f.BoolVar(&o.Restart, "restart", true, "kill and restart the application at the end")
	f.Float64Var(&o.Limits.MinAvailableMB, "min-free-mb", 700, "stop when available RAM falls below this")
	f.Float64Var(&o.Limits.MinCommitMB, "min-commit-mb", 2000, "stop when commit headroom falls below this")
	f.Float64Var(&o.Limits.MaxEngineMB, "max-engine-mb", 0, "stop when the application exceeds this (default: twice the expected)")
	f.BoolVar(&o.Decode, "decode", true, "add a destination that decodes everything with FFmpeg")
	f.BoolVar(&o.AllowRunning, "allow-running", false, "run even with OBS or the controller open")
	f.BoolVar(&o.Trace, "trace", false, "record a timeline to attribute timing deviations (relays the publisher)")
	f.BoolVar(&o.KeepAwake, "keep-awake", false, "ask the system not to sleep while the run lasts; no setting is changed")
	f.BoolVar(&check, "check", false, "only report whether there are enough resources")
	f.BoolVar(&cleanup, "cleanup", false, "only remove what a killed run in -out left behind")
	if err := f.Parse(args); err != nil {
		return o, false, false, err
	}

	for _, part := range strings.Split(*delays, ",") {
		d, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || d < 1 {
			return o, false, false, fmt.Errorf("bad delay %q", part)
		}
		o.Delays = append(o.Delays, d)
	}
	o.MaxDelay = max(o.MaxDelay, slices.Max(o.Delays))
	if _, err := fmt.Sscanf(o.Size, "%dx%d", &o.Width, &o.Height); err != nil {
		return o, false, false, fmt.Errorf("bad size %q", o.Size)
	}
	if o.VideoBps, err = parseBitrate(o.Bitrate); err != nil {
		return o, false, false, err
	}
	if o.Destinations < 1 || (o.Faults && o.Destinations < 3) {
		return o, false, false, errors.New("need at least 1 destination, or 3 with faults")
	}
	o.Step = o.StepLength.String()
	if o.Bin, err = filepath.Abs(o.Bin); err != nil {
		return o, false, false, err
	}
	o.Out, err = filepath.Abs(o.Out)
	return o, check, cleanup, err
}

func main() {
	o, check, cleanup, err := parseOptions(os.Args[1:])
	if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		var status string
		switch {
		case cleanup:
			err = removeLeftovers(o.Out)
			status = statusPassed
		default:
			status, err = execute(ctx, o, check)
		}
		if err == nil && status != statusPassed {
			stop()
			os.Exit(1)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "soak:", err)
		os.Exit(2)
	}
}

func execute(ctx context.Context, o options, checkOnly bool) (string, error) {
	if err := os.MkdirAll(o.Out, 0o700); err != nil {
		return "", err
	}
	need := estimateMemory(o.VideoBps, o.Width, o.Height, time.Duration(o.MaxDelay)*time.Second)
	if o.Limits.MaxEngineMB == 0 {
		o.Limits.MaxEngineMB = need.EngineMB * 2
	}

	machine, err := systemMemory()
	if err != nil {
		return "", fmt.Errorf("read memory: %w", err)
	}
	disk, err := freeDiskMB(o.Out)
	if err != nil {
		return "", fmt.Errorf("read disk space: %w", err)
	}
	var programs []string
	if !o.AllowRunning {
		if programs, err = streamingPrograms(); err != nil {
			return "", err
		}
	}
	fmt.Printf("RAM: %.0f MB total, %.0f available; commit headroom %.0f of %.0f MB; disk %.0f MB free\n",
		machine.TotalMB, machine.AvailableMB, machine.CommitHeadroomMB, machine.CommitLimitMB, disk)
	fmt.Printf("expected: buffer %.0f MB, application %.0f MB, whole test %.0f MB\n", need.BufferMB, need.EngineMB, need.total())
	if problems := preflight(machine, disk, need, o.Limits, programs); len(problems) > 0 {
		return "", fmt.Errorf("not enough resources to start:\n  %s", strings.Join(problems, "\n  "))
	}
	if checkOnly {
		fmt.Println("resources are sufficient")
		return statusPassed, nil
	}

	if err := killChildrenOnExit(); err != nil {
		return "", fmt.Errorf("prepare child cleanup: %w", err)
	}
	if err := removeLeftovers(o.Out); err != nil {
		return "", err
	}
	if o.KeepAwake {
		release, err := keepAwake()
		if err != nil {
			return "", fmt.Errorf("keep the computer awake: %w", err)
		}
		defer release()
	}
	r := &run{o: o, expected: need, machine: machine}
	if err := r.setup(); err != nil {
		r.teardown()
		return "", err
	}
	defer r.teardown()
	return r.drive(ctx)
}
