package main

import (
	"context"
	"debug/buildinfo"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// keyframeSlack is how much more than requested the applied delay may be: cuts
// happen on keyframes, published every two seconds.
const keyframeSlack = 2.5

// evidence counts what the run actually observed, as opposed to what it asked
// for.
type evidence struct {
	DelayCommands        int    `json:"delayCommands"`
	Confirmed            int    `json:"confirmedDelayChanges"`
	PublisherDisconnects int    `json:"publisherDisconnections"`
	PublisherReconnects  int    `json:"publisherReconnections"`
	Failures             int    `json:"destinationFailuresInjected"`
	Recoveries           int    `json:"destinationRecoveries"`
	UnexpectedReconnects int    `json:"unexpectedReconnections"`
	HealthyDropped       uint64 `json:"healthyPacketsDropped"`
	DecodedFrames        int    `json:"decodedVideoFrames"`
	DecoderErrors        int    `json:"decoderErrorLines"`
	AllDropped           uint64 `json:"packetsDroppedAllDestinations"` // includes the ones made slow on purpose
	ProtectionRecovered  int    `json:"protectionHeldAfterPublisherReturn"`
}

type span struct {
	First float64 `json:"first"`
	Last  float64 `json:"last"`
	Peak  float64 `json:"peak"`
}

type load struct {
	Mean float64 `json:"mean"`
	Peak float64 `json:"peak"`
}

// version returns what the tested executable says about itself.
func version(path string) string {
	out, err := exec.Command(path, "-version").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

// harnessRevision is the commit this tool was built from; "go run" records none.
func harnessRevision() string {
	path, err := os.Executable()
	if err != nil {
		return "unknown"
	}
	return revision(path)
}

type environment struct {
	OS         string `json:"os"`
	Processors int    `json:"logicalProcessors"`
	// Runner is set on GitHub Actions: its figures are those of a virtual
	// machine.
	Runner string `json:"githubRunnerImage,omitempty"`
}

func host() environment {
	e := environment{OS: runtime.GOOS + "/" + runtime.GOARCH, Processors: runtime.NumCPU()}
	if image := os.Getenv("ImageOS"); os.Getenv("GITHUB_ACTIONS") == "true" {
		e.Runner = strings.TrimSpace(image + " " + os.Getenv("ImageVersion"))
	}
	return e
}

// revision returns the commit an executable was built from.
func revision(path string) string {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return "unknown"
	}
	commit, suffix := "unknown", ""
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision":
			commit = s.Value
		case s.Key == "vcs.modified" && s.Value == "true":
			suffix = " (modified)"
		}
	}
	return commit + suffix
}

func (r *run) count(add func(*evidence)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	add(&r.evidence)
}

func (r *run) change(path string, seconds int) {
	var body any
	if seconds > 0 {
		body = map[string]int{"seconds": seconds}
	}
	r.post(path, body)
	r.count(func(e *evidence) { e.DelayCommands++ })
}

// confirm checks that the application reports the requested delay as applied.
func (r *run) confirm(seconds int) {
	var st status
	if err := r.call("GET", "status", nil, &st); err != nil {
		r.violate("status after a delay change: %v", err)
		return
	}
	applied := st.Delay.AppliedSeconds
	if applied < float64(seconds)-tolerance || applied > float64(seconds)+keyframeSlack {
		r.violate("asked for %d s, %.2f s applied (%s)", seconds, applied, st.Delay.State)
		return
	}
	r.event("applied %.2f s (%s)", applied, st.Delay.State)
	r.count(func(e *evidence) { e.Confirmed++ })
}

// await polls until ok or the limit passes; false when the run ended meanwhile.
func await(ctx context.Context, limit time.Duration, ok func() bool) (met, running bool) {
	deadline := time.Now().Add(limit)
	for {
		if ok() {
			return true, true
		}
		if time.Now().After(deadline) {
			return false, true
		}
		select {
		case <-ctx.Done():
			return false, false
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// recovered checks that a destination that was cut off connected again and
// receives media.
func (r *run) recovered(ctx context.Context, s *sink, before sinkStats) bool {
	met, running := await(ctx, 30*time.Second, func() bool {
		now := s.stats()
		return now.Sessions > before.Sessions && now.Packets > before.Packets
	})
	if !running {
		return false
	}
	r.count(func(e *evidence) { e.Failures++ })
	if !met {
		r.violate("%s did not recover from an injected failure", s.name)
		return true
	}
	r.event("%s reconnected (session %d)", s.name, s.stats().Sessions)
	r.count(func(e *evidence) { e.Recoveries++ })
	return true
}

func (r *run) publishing() (bool, error) {
	var st status
	err := r.call("GET", "status", nil, &st)
	return st.Ingest.Publishing, err
}

// dropPublisher ends the publisher for ten seconds, then starts it again,
// requiring the application to see both and to hold the protected delay again.
func (r *run) dropPublisher(ctx context.Context, settle time.Duration, protected int) bool {
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	r.event("publisher disconnects for 10 s")
	r.stopPublisher()
	if !wait(10 * time.Second) {
		return false
	}
	if publishing, err := r.publishing(); err != nil {
		r.violate("status after the publisher stopped: %v", err)
	} else if publishing {
		r.violate("the publisher did not disconnect: the scenario was not exercised")
	} else {
		r.event("the application reports no publisher")
		r.count(func(e *evidence) { e.PublisherDisconnects++ })
	}

	first := r.destinations[0].server
	before := first.stats().Packets
	if err := r.startPublisher(); err != nil {
		r.violate("publisher restart: %v", err)
	}
	met, running := await(ctx, publisherGrace, func() bool {
		publishing, err := r.publishing()
		return err == nil && publishing && first.stats().Packets > before
	})
	if !running {
		return false
	}
	if !met {
		r.violate("media did not resume after the publisher came back")
	} else {
		r.event("publisher connected again and %s receives media", first.name)
		r.count(func(e *evidence) { e.PublisherReconnects++ })
	}
	if !wait(settle) {
		return false
	}
	var st status
	if err := r.call("GET", "status", nil, &st); err != nil {
		r.violate("status after the publisher returned: %v", err)
	} else if st.Delay.Protection != "protected" || st.Delay.AppliedSeconds < float64(protected)-tolerance {
		r.violate("protection %s with %.2f s of %d s after the publisher returned", st.Delay.Protection, st.Delay.AppliedSeconds, protected)
	} else {
		r.event("protection holds %.2f s again", st.Delay.AppliedSeconds)
		r.count(func(e *evidence) { e.ProtectionRecovered++ })
	}
	return true
}

// decoder is a destination that is a real decoder: FFmpeg receiving the stream
// and decoding all of it.
type decoder struct {
	cmd           *exec.Cmd
	log, progress string
	platform      string
	exited        chan struct{}
	logFile       *os.File
}

func (r *run) startDecoder() error {
	addr, err := freeAddr()
	if err != nil {
		return err
	}
	d := &decoder{log: r.file("decoder.log"), progress: r.file("decoder-progress.txt"), exited: make(chan struct{})}
	if d.logFile, err = os.Create(d.log); err != nil {
		return err
	}
	d.cmd = exec.Command("ffmpeg", "-hide_banner", "-nostdin", "-v", "error", "-stats_period", "5",
		"-progress", d.progress, "-listen", "1", "-i", "rtmp://"+addr+"/live/"+fakeKey,
		// two outputs: decoded frames ("null" in the log), and the packets exactly as
		// received, copied ("md5" in the log). A timestamp warning from "md5" is in
		// what the application sent; one only from "null" comes from decoding.
		"-map", "0", "-f", "null", "-",
		"-map", "0", "-c", "copy", "-f", "md5", "-")
	d.cmd.Stderr = d.logFile
	d.cmd.WaitDelay = 2 * time.Second
	if err := d.cmd.Start(); err != nil {
		return err
	}
	r.decoder = d
	go func() {
		_ = d.cmd.Wait()
		close(d.exited)
	}()
	if err := r.addPlatform("healthy-decoder", "rtmp://"+addr+"/live"); err != nil {
		return err
	}
	for id, name := range r.platforms {
		if name == "healthy-decoder" {
			d.platform = id
		}
	}
	return nil
}

func (d *decoder) kill() {
	if d == nil {
		return
	}
	for _, pid := range descendants(d.cmd.Process.Pid) {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill() // it may have exited already
		}
	}
	<-d.exited
	_ = d.logFile.Close()
}

// finishDecoder ends the decoder destination the way a user would, by removing
// it, and reads what the decoder reported.
func (r *run) finishDecoder() {
	d := r.decoder
	if d == nil {
		return
	}
	removedAt := -1 // log size when the run removed the destination
	select {
	case <-d.exited:
		r.violate("the decoder ended before the run did")
	default:
		var st status
		if err := r.call("GET", "status", nil, &st); err != nil {
			r.violate("status of the decoder destination: %v", err)
		}
		for _, p := range st.Platforms {
			if p.ID == d.platform && p.Connections > 1 {
				r.violate("the decoder destination connected %d times, want 1", p.Connections)
				r.count(func(e *evidence) { e.UnexpectedReconnects += p.Connections - 1 })
			}
		}
		if info, err := d.logFile.Stat(); err == nil {
			removedAt = int(info.Size())
		}
		if err := r.call("DELETE", "platforms/"+d.platform, nil, nil); err != nil {
			r.violate("removing the decoder destination: %v", err)
		} else {
			delete(r.platforms, d.platform)
		}
		select {
		case <-d.exited:
		case <-time.After(20 * time.Second):
			r.event("the decoder did not end by itself")
		}
	}
	d.kill()
	r.decoder = nil

	log, err := os.ReadFile(d.log)
	if err != nil {
		r.violate("decoder log: %v", err)
		return
	}
	// a run stopped early may end before the decoder reported anything: that is
	// an interruption, not a failure
	complete := r.stopReason == ""
	progress, err := os.ReadFile(d.progress)
	if err != nil && complete {
		r.violate("decoder progress: %v", err)
	}
	frames, lines := lastFrame(string(progress)), decoderErrors(string(log), removedAt)
	for _, d := range r.destinations {
		if d.healthy {
			r.count(func(e *evidence) { e.UnexpectedReconnects += max(d.server.stats().Sessions-1, 0) })
		}
	}
	r.count(func(e *evidence) { e.DecodedFrames, e.DecoderErrors = frames, len(lines) })
	if frames == 0 && complete {
		r.violate("the decoder decoded no video")
	}
	if len(lines) > 0 {
		r.violate("the decoder reported %d error lines, first: %s", len(lines), lines[0])
	}
}

// decoderErrors returns the error lines of the decoder log. Removing the
// destination closes its connection without an RTMP goodbye, which FFmpeg
// reports as an I/O error: that one line is expected, and only after removal.
func decoderErrors(log string, removedAt int) []string {
	if removedAt < 0 || removedAt > len(log) {
		return nonEmptyLines(log)
	}
	lines := nonEmptyLines(log[:removedAt])
	for _, l := range nonEmptyLines(log[removedAt:]) {
		if !strings.HasSuffix(l, "Error during demuxing: I/O error") {
			lines = append(lines, l)
		}
	}
	return lines
}

func nonEmptyLines(s string) []string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// lastFrame returns the last frame count of an FFmpeg -progress file.
func lastFrame(progress string) int {
	frames := 0
	for _, l := range nonEmptyLines(progress) {
		if v, ok := strings.CutPrefix(l, "frame="); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				frames = n
			}
		}
	}
	return frames
}
