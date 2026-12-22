package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

const (
	fakeKey = "soak-fake-key"
	// tolerance when comparing the enforced delay with the requested one
	tolerance      = 0.1
	sampleEvery    = 5 * time.Second
	reportEvery    = time.Minute
	stallLimit     = 20 * time.Second
	publisherGrace = 30 * time.Second // after (re)starting, before expecting media
	maxSkewMS      = 1500
	maxDriftMS     = 2000
	// credentials created by a run, so they can be removed even if it is killed
	credentialFile = "credentials.txt"
)

type destination struct {
	name    string
	healthy bool // no failure is injected: it must stay in one session
	server  *sink
}

type run struct {
	o        options
	expected estimate
	machine  system

	ingest, api, token string
	destinations       []*destination
	flaky, behind      *sink
	network            *proxy
	platforms          map[string]string // id to destination name

	start           time.Time
	trace           *trace // only with -trace
	feed            string // where the publisher sends
	events, samples *os.File
	cancel          context.CancelFunc

	mu             sync.Mutex
	engine         *exec.Cmd
	publisher      *exec.Cmd
	publisherSince time.Time // zero while deliberately stopped
	violations     []string
	stopReason     string
	taken          []sample
	cycles         int
	evidence       evidence
	decoder        *decoder
	lastProgress   map[string]progress
	stalled        map[string]bool
}

type progress struct {
	packets uint64
	at      time.Time
}

type status struct {
	Ingest struct {
		Publishing bool
	}
	Delay struct {
		State, Protection                string
		RequestedSeconds, AppliedSeconds float64
		Covering                         bool
	}
	Buffer struct {
		Seconds float64
		Bytes   uint64
		Packets int
	}
	Platforms []struct {
		ID, State           string
		Connections, Queued int
		Dropped             uint64
	}
	Metrics struct {
		CPUPercent          float64
		Goroutines          int
		AllocBytesPerSecond float64
		AllocsPerSecond     float64
		Runtime             struct {
			HeapLiveBytes, HeapRetainedBytes, GCCycles, GCPauseMaxMicros uint64
		}
		TimelineClamps, BufferResyncs uint64
		DelayRecoveries               uint64
	}
}

func freeAddr() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer ln.Close()
	return ln.Addr().String(), nil
}

// removeLeftovers deletes the credentials listed by an earlier run in dir.
func removeLeftovers(dir string) error {
	path := filepath.Join(dir, credentialFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	store, err := secrets.System()
	if err != nil {
		return err
	}
	for _, id := range strings.Fields(string(data)) {
		if err := store.Delete(id); err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return fmt.Errorf("remove test credential: %w", err)
		}
	}
	_ = os.Remove(filepath.Join(dir, "api-token"))
	return os.Remove(path)
}

func (r *run) file(name string) string { return filepath.Join(r.o.Out, name) }

// maxBufferMB is the byte limit configured for the application's buffer.
func (r *run) maxBufferMB() int { return min(max(int(r.expected.BufferMB*1.5), 256), 8192) }

func (r *run) setup() error {
	var err error
	_ = os.Remove(r.file("stop"))
	if r.events, err = os.Create(r.file("events.log")); err != nil {
		return err
	}
	if r.samples, err = os.Create(r.file("samples.csv")); err != nil {
		return err
	}
	fmt.Fprintln(r.samples, csvHeader)
	r.platforms, r.lastProgress, r.stalled = map[string]string{}, map[string]progress{}, map[string]bool{}

	if r.ingest, err = freeAddr(); err != nil {
		return err
	}
	if r.api, err = freeAddr(); err != nil {
		return err
	}
	cfg := map[string]any{
		"ingestAddress": r.ingest, "apiAddress": r.api, "hotkeys": []any{},
		"maxDelaySeconds": r.o.MaxDelay, "maxBufferMB": r.maxBufferMB(),
		"defaultDelaySeconds": min(30, r.o.MaxDelay), "protectionDelaySeconds": min(30, r.o.MaxDelay),
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(r.file("config.json"), data, 0o600); err != nil {
		return err
	}
	if err := r.startEngine(); err != nil {
		return err
	}

	for i := range r.o.Destinations {
		d := &destination{name: fmt.Sprintf("healthy%d", i+1), healthy: true}
		if r.o.Faults && i == 1 {
			d.name, d.healthy = "flaky", false
		}
		if r.o.Faults && i == 2 {
			d.name, d.healthy = "network", false
		}
		if d.server, err = startSink(d.name, "127.0.0.1:0", time.Second/time.Duration(r.o.FPS)); err != nil {
			return err
		}
		d.server.note = r.event
		addr := d.server.addr
		switch d.name {
		case "flaky":
			r.flaky = d.server
		case "network":
			r.behind = d.server
			if r.network, err = startProxy(addr); err != nil {
				return err
			}
			addr = r.network.ln.Addr().String()
		}
		r.destinations = append(r.destinations, d)
		if err := r.addPlatform(d.name, "rtmp://"+addr+"/live"); err != nil {
			return err
		}
	}
	if r.o.Decode {
		if err := r.startDecoder(); err != nil {
			return fmt.Errorf("start the decoder destination: %w", err)
		}
	}
	r.start = time.Now()
	r.feed = r.ingest
	if r.o.Trace {
		if err := r.startTrace(); err != nil {
			return fmt.Errorf("start the trace: %w", err)
		}
	}
	return r.startPublisher()
}

func (r *run) addPlatform(name, url string) error {
	var created struct{ ID string }
	body := map[string]any{"name": name, "url": url, "streamKey": fakeKey, "enabled": true}
	if err := r.call("POST", "platforms", body, &created); err != nil {
		return fmt.Errorf("add platform: %w", err)
	}
	r.platforms[created.ID] = name
	f, err := os.OpenFile(r.file(credentialFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, created.ID)
	return errors.Join(err, f.Close())
}

func (r *run) startEngine() error {
	cmd := exec.Command(r.o.Bin, "-config", r.file("config.json"), "-no-tray", "-no-hotkeys", "-profiling")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", r.o.Bin, err)
	}
	r.mu.Lock()
	r.engine = cmd
	r.mu.Unlock()

	deadline := time.Now().Add(15 * time.Second)
	for {
		token, err := os.ReadFile(r.file("api-token"))
		if err == nil {
			r.token = strings.TrimSpace(string(token))
			if err = r.call("GET", "health", nil, nil); err == nil {
				return nil
			}
		}
		if time.Now().After(deadline) {
			r.event("application log after the failed start: %s", r.logTail())
			return fmt.Errorf("the application did not start: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// logTail is the end of the application's own log, for a start that failed.
func (r *run) logTail() string {
	data, err := os.ReadFile(filepath.Join(filepath.Dir(r.file("config.json")), "logs", "ldc.log"))
	if err != nil {
		return "no log: " + err.Error()
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	return strings.Join(lines[max(len(lines)-12, 0):], " | ")
}

func (r *run) startPublisher() error {
	gop := fmt.Sprint(2 * r.o.FPS)
	rate := r.o.Bitrate
	// without the initial burst of -re, which would be counted against the
	// application as drift from real time (issue #48). When this computer stalls,
	// what was not sent goes at once, as from an encoder that was only held up:
	// the default of 1.05 times real time takes a minute to repay three seconds,
	// so that stalls add up into drift the application did not cause.
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-readrate", "1", "-readrate_initial_burst", "0.001",
		"-readrate_catchup", "1000",
		"-f", "lavfi", "-i", fmt.Sprintf("testsrc2=size=%s:rate=%d", r.o.Size, r.o.FPS),
		"-f", "lavfi", "-i", "anoisesrc=sample_rate=48000:amplitude=0.2",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-b:v", rate, "-minrate", rate, "-maxrate", rate, "-bufsize", rate,
		"-x264-params", "nal-hrd=cbr", "-g", gop, "-keyint_min", gop, "-sc_threshold", "0",
		"-c:a", "aac", "-b:a", "160k", "-ac", "2",
		"-f", "flv", "rtmp://"+r.feed+"/live/soak")
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return err
	}
	r.mu.Lock()
	r.publisher, r.publisherSince = cmd, time.Now()
	r.mu.Unlock()
	return nil
}

func stopProcess(c *exec.Cmd) {
	if c != nil && c.Process != nil {
		_ = c.Process.Kill()
		_ = c.Wait()
	}
}

func (r *run) stopPublisher() {
	r.mu.Lock()
	cmd := r.publisher
	r.publisher, r.publisherSince = nil, time.Time{}
	r.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	// the real FFmpeg may be a child: ending only the launcher would leave it
	// publishing
	for _, pid := range descendants(cmd.Process.Pid)[1:] {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill() // it may have exited meanwhile
		}
	}
	stopProcess(cmd)
}

// teardown ends the processes and removes what the run created, keeping the
// results.
func (r *run) teardown() {
	r.stopPublisher()
	r.decoder.kill()
	for id := range r.platforms {
		if err := r.call("DELETE", "platforms/"+id, nil, nil); err != nil {
			fmt.Fprintf(os.Stderr, "soak: removing platform: %v\n", err)
		}
	}
	stopProcess(r.engine)
	// also covers an application that no longer answers
	if err := removeLeftovers(r.o.Out); err != nil {
		fmt.Fprintf(os.Stderr, "soak: %v\n", err)
	}
	for _, d := range r.destinations {
		d.server.down()
	}
	r.trace.close()
}

func (r *run) request(method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, "http://"+r.api+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	client := http.Client{Timeout: 10 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		res.Body.Close()
		return nil, fmt.Errorf("%s %s: %s", method, path, res.Status)
	}
	return res, nil
}

func (r *run) call(method, path string, body, result any) error {
	res, err := r.request(method, "/api/"+path, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if result == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(result)
}

// profile saves a runtime profile of the application.
func (r *run) profile(name, file string) {
	res, err := r.request("GET", "/debug/pprof/"+name, nil)
	if err != nil {
		r.event("profile %s not saved: %v", name, err)
		return
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err == nil {
		err = os.WriteFile(r.file(file), data, 0o600)
	}
	if err != nil {
		r.event("profile %s not saved: %v", name, err)
	}
}

func (r *run) event(format string, args ...any) {
	line := fmt.Sprintf("%8.1fs %s", time.Since(r.start).Seconds(), fmt.Sprintf(format, args...))
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Println(line)
	fmt.Fprintln(r.events, line)
}

func (r *run) violate(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	r.event("VIOLATION: %s", text)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.violations) < 100 {
		r.violations = append(r.violations, text)
	}
}

// halt ends the run early, keeping the first reason.
func (r *run) halt(reason string) {
	r.event("stopping: %s", reason)
	r.mu.Lock()
	if r.stopReason == "" {
		r.stopReason = reason
	}
	r.mu.Unlock()
	r.cancel()
}

func (r *run) post(path string, body any) {
	if err := r.call("POST", path, body, nil); err != nil {
		r.violate("request %s failed: %v", path, err)
	}
}

func (r *run) drive(parent context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(parent, r.o.Duration)
	defer cancel()
	r.cancel = cancel

	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		go r.watchStalls(ctx)
		if r.trace != nil {
			go r.trace.heartbeat(ctx)
			go r.traceLoop(ctx)
		}
		r.sampleLoop(ctx)
	}()
	r.scenario(ctx)
	<-sampled

	if parent.Err() != nil {
		r.halt("cancelled by the user")
	}
	r.profile("heap", "heap-late.pb.gz")
	r.profile("goroutine", "goroutine-late.pb.gz")
	r.checkDestinations()
	r.finishDecoder()
	if r.stopReason == "" && r.cycles == 0 {
		r.violate("no complete scenario cycle: the run is too short for its step length")
	}
	if r.o.Restart && r.stopReason == "" {
		r.restartEngine()
	}

	s := r.summary(true)
	if err := s.write(r.o.Out); err != nil {
		return "", err
	}
	fmt.Println("\n" + s.markdown())
	return s.Status, errors.Join(r.events.Sync(), r.samples.Sync())
}

// scenario repeats delay changes and failures until the time is up.
func (r *run) scenario(ctx context.Context) {
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	step := r.o.StepLength
	short := step / 4

	for i := 0; ctx.Err() == nil; i++ {
		d := r.o.Delays[i%len(r.o.Delays)]
		long := time.Duration(d)*time.Second + short

		steps := []func() bool{
			func() bool {
				r.event("delay %d s", d)
				r.change("delay/set", d)
				ok := wait(max(step, long))
				if ok {
					r.confirm(d)
				}
				return ok
			},
		}
		if r.o.Faults {
			steps = append(steps,
				func() bool {
					r.event("destination goes down for %v", short)
					before := r.flaky.stats()
					r.flaky.down()
					ok := wait(short)
					if err := r.flaky.up(); err != nil {
						r.violate("test server restart: %v", err)
					}
					return ok && wait(step) && r.recovered(ctx, r.flaky, before)
				},
				func() bool {
					r.event("network latency 300 ms")
					r.network.latency.Store(int64(300 * time.Millisecond))
					defer r.network.heal()
					return wait(step)
				},
				func() bool {
					r.event("destination stops reading for %v", short)
					r.network.stalled.Store(true)
					defer r.network.heal()
					return wait(short)
				},
				func() bool {
					r.event("destination slower than the stream for %v", short)
					r.network.rate.Store(200 << 10)
					defer r.network.heal()
					return wait(short)
				},
				func() bool {
					r.event("connection reset")
					before := r.behind.stats()
					r.network.reset()
					return wait(step) && r.recovered(ctx, r.behind, before)
				},
			)
		}
		steps = append(steps,
			func() bool {
				r.event("rapid changes")
				for _, s := range []int{1, d, max(d/3, 1), d, 0, d} {
					if s == 0 {
						r.change("delay/disable", 0)
					} else {
						r.change("delay/set", s)
					}
					if !wait(time.Second) {
						return false
					}
				}
				ok := wait(long)
				if ok {
					r.confirm(d)
				}
				return ok
			},
			func() bool {
				lower := max(d/2, 1)
				r.event("lower delay: %d s", lower)
				r.change("delay/set", lower)
				ok := wait(step)
				if ok {
					r.confirm(lower)
				}
				return ok
			},
			func() bool {
				r.event("protection %d s", d)
				r.change("protection/enable", d)
				ok := wait(long)
				if ok {
					r.confirm(d)
				}
				return ok
			},
			func() bool { return r.dropPublisher(ctx, max(step, long), d) },
			func() bool {
				r.event("delay beyond the maximum is refused")
				if err := r.call("POST", "delay/set", map[string]int{"seconds": 100000}, nil); err == nil {
					r.violate("a delay above the maximum was accepted")
				}
				r.event("return to live")
				// protection is on here: only the explicit request may end it
				if err := r.call("POST", "delay/disable", nil, nil); err == nil {
					r.violate("an ordinary command removed protection")
				}
				r.post("delay/disable", map[string]bool{"confirm": true})
				r.count(func(e *evidence) { e.DelayCommands++ })
				ok := wait(step)
				if ok {
					r.confirm(0)
				}
				return ok
			},
		)
		for _, s := range steps {
			if !s() {
				return
			}
		}
		r.mu.Lock()
		r.cycles++
		r.mu.Unlock()
	}
}

// steadyAfter is when the buffer should be full.
func (r *run) steadyAfter() float64 { return float64(r.o.MaxDelay) + 30 }

// watchStalls records when this computer stopped running the test itself, which
// makes every packet look late whatever the application did.
func (r *run) watchStalls(ctx context.Context) {
	const every, long = 100 * time.Millisecond, 500 * time.Millisecond
	tick := time.NewTicker(every)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if gap := time.Since(last); gap > long {
			r.event("the computer running the test stalled for %v", gap.Round(time.Millisecond))
		}
		last = time.Now()
	}
}

func (r *run) sampleLoop(ctx context.Context) {
	tick := time.NewTicker(sampleEvery)
	defer tick.Stop()
	lastReport := time.Now()
	profiled := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		r.sampleOnce()
		if !profiled && time.Since(r.start).Seconds() >= r.steadyAfter() {
			profiled = true
			r.profile("heap", "heap-early.pb.gz")
		}
		if _, err := os.Stat(r.file("stop")); err == nil {
			r.halt("a stop file was created")
		}
		// a partial report survives even if this process is killed
		if time.Since(lastReport) >= reportEvery {
			lastReport = time.Now()
			if err := r.summary(false).write(r.o.Out); err != nil {
				r.event("partial report: %v", err)
			}
		}
	}
}

func (r *run) sampleOnce() {
	var st status
	asked := time.Now()
	if err := r.call("GET", "status", nil, &st); err != nil {
		r.violate("the application stopped answering: %v", err)
		r.halt("the application stopped answering")
		return
	}
	answered := time.Since(asked)
	r.mu.Lock()
	engine, publisher, since := r.engine, r.publisher, r.publisherSince
	r.mu.Unlock()

	app, err := processUsage(engine.Process.Pid)
	if err != nil {
		r.violate("process figures: %v", err)
	}
	var feeder usage
	if publisher != nil {
		for _, pid := range descendants(publisher.Process.Pid) {
			u, _ := processUsage(pid) // it may just have exited
			feeder.Private += u.Private
		}
	}
	self, err := processUsage(os.Getpid())
	if err != nil {
		r.event("own figures: %v", err)
	}
	machine, err := systemMemory()
	if err != nil {
		r.halt("system memory cannot be read: " + err.Error())
		return
	}

	m := st.Metrics
	s := sample{
		Seconds: time.Since(r.start).Seconds(),
		CPU:     m.CPUPercent, Goroutines: m.Goroutines, Handles: app.Handles,
		WorkingMB: mb(app.WorkingSet), PrivateMB: mb(app.Private),
		HeapLiveMB: mb(m.Runtime.HeapLiveBytes), HeapKeptMB: mb(m.Runtime.HeapRetainedBytes),
		GCCycles: m.Runtime.GCCycles, GCPauseMaxUs: m.Runtime.GCPauseMaxMicros,
		AllocMBps: m.AllocBytesPerSecond / (1 << 20), AllocsPerSec: m.AllocsPerSecond,
		BufferSec: st.Buffer.Seconds, BufferMB: mb(st.Buffer.Bytes), Packets: st.Buffer.Packets,
		PublisherMB: mb(feeder.Private), ToolMB: mb(self.Private),
		AvailableMB: machine.AvailableMB, CommitMB: machine.CommitHeadroomMB,
		State: st.Delay.State, Protection: st.Delay.Protection,
		Requested: st.Delay.RequestedSeconds, Applied: st.Delay.AppliedSeconds,
		Clamps: m.TimelineClamps, Resyncs: m.BufferResyncs, Recoveries: m.DelayRecoveries,
		APIMillis: float64(answered.Microseconds()) / 1000,
	}
	var dropped uint64
	for _, p := range st.Platforms {
		dropped += p.Dropped
		s.Reconnects += max(p.Connections-1, 0)
		if strings.HasPrefix(r.platforms[p.ID], "healthy") {
			s.QueuedMax = max(s.QueuedMax, p.Queued)
			s.Dropped += p.Dropped
		}
	}
	if (s.Protection == "protected" || s.Protection == "degraded") && !st.Delay.Covering && s.Applied < s.Requested-tolerance {
		r.violate("%s with %.2f s applied of %.0f s requested", s.Protection, s.Applied, s.Requested)
	}
	r.checkProgress(since)

	r.mu.Lock()
	r.evidence.AllDropped = max(r.evidence.AllDropped, dropped)
	r.taken = append(r.taken, s)
	fmt.Fprintln(r.samples, s.csv())
	r.mu.Unlock()

	if reason := guard(machine, s.PrivateMB, r.o.Limits); reason != "" {
		r.halt(reason)
	}
}

// checkProgress reports a healthy destination that stops receiving although the
// publisher has been running for a while.
func (r *run) checkProgress(publisherSince time.Time) {
	now := time.Now()
	for _, d := range r.destinations {
		if !d.healthy {
			continue
		}
		packets := d.server.stats().Packets
		last, ok := r.lastProgress[d.name]
		expected := !publisherSince.IsZero() && now.Sub(publisherSince) > publisherGrace
		if !ok || packets != last.packets || !expected {
			r.lastProgress[d.name], r.stalled[d.name] = progress{packets, now}, false
			continue
		}
		if now.Sub(last.at) >= stallLimit && !r.stalled[d.name] {
			r.stalled[d.name] = true
			r.violate("%s received nothing for %v while publishing", d.name, stallLimit)
		}
	}
}

func (r *run) sinkStats() map[string]sinkStats {
	all := map[string]sinkStats{}
	for _, d := range r.destinations {
		all[d.name] = d.server.stats()
	}
	return all
}

func (r *run) checkDestinations() {
	for _, d := range r.destinations {
		s := d.server.stats()
		if s.Backwards > 0 {
			r.violate("%s: %d packets with a decoding timestamp that did not increase", d.name, s.Backwards)
		}
		if s.Packets == 0 && time.Since(r.start) > publisherGrace {
			r.violate("%s received nothing", d.name)
		}
		if d.healthy && s.Sessions > 1 {
			r.violate("%s reconnected: %d sessions, want 1", d.name, s.Sessions)
		}
		if s.OffGrid > 0 {
			r.violate("%s: %d video timestamp steps off the frame grid", d.name, s.OffGrid)
		}
		if s.SharedSlots > 0 {
			r.violate("%s: %d video frames presented in the slot of another frame", d.name, s.SharedSlots)
		}
		if d.healthy && s.DriftMS > maxDriftMS {
			r.violate("%s: media %d ms away from real time", d.name, s.DriftMS)
		}
		if d.healthy && s.MaxSkewMS > maxSkewMS {
			r.violate("%s: audio and video %d ms apart", d.name, s.MaxSkewMS)
		}
	}
	r.mu.Lock()
	n := len(r.taken)
	var dropped uint64
	if n > 0 {
		dropped = r.taken[n-1].Dropped
	}
	r.mu.Unlock()
	if dropped > 0 {
		r.violate("healthy destinations lost %d packets", dropped)
	}
}

// restartEngine kills the application and checks that it resumes publishing.
func (r *run) restartEngine() {
	r.event("application killed and started again")
	first := r.destinations[0].server
	before := first.stats().Packets
	r.stopPublisher()
	stopProcess(r.engine)
	if err := r.startEngine(); err != nil {
		r.violate("restart: %v", err)
		return
	}
	if err := r.startPublisher(); err != nil {
		r.violate("publisher restart: %v", err)
		return
	}
	time.Sleep(15 * time.Second)
	if first.stats().Packets <= before {
		r.violate("publishing did not resume after a restart")
	}
}

func (r *run) summary(finished bool) summary {
	sinks := r.sinkStats()
	r.mu.Lock()
	defer r.mu.Unlock()

	s := summary{
		Status:     verdict(finished, r.stopReason, len(r.violations)),
		StopReason: r.stopReason,
		Planned:    r.o.Duration.String(),
		Settings:   r.o, Machine: r.machine, Expected: r.expected,
		SteadyAfter: r.steadyAfter(), Trends: map[string]trend{},
		Sinks: sinks, Cycles: r.cycles, Evidence: r.evidence, Commit: revision(r.o.Bin),
		Version: version(r.o.Bin), Harness: harnessRevision(), Host: host(), MaxBufferMB: r.maxBufferMB(),
		Violations: append([]string{}, r.violations...),
		Trace:      r.trace.summary(),
	}
	if n := len(r.taken); n > 0 {
		last := r.taken[n-1]
		s.Sampled = (time.Duration(last.Seconds) * time.Second).String()
		s.Clamps, s.Resyncs, s.Recoveries = last.Clamps, last.Resyncs, last.Recoveries
		s.Evidence.HealthyDropped = last.Dropped
		s.PrivateMB = span{First: r.taken[0].PrivateMB, Last: last.PrivateMB}
		for _, x := range r.taken {
			s.PrivateMB.Peak = max(s.PrivateMB.Peak, x.PrivateMB)
			s.CPU.Peak = max(s.CPU.Peak, x.CPU)
			s.CPU.Mean += x.CPU / float64(n)
			s.BufferPeakMB = max(s.BufferPeakMB, x.BufferMB)
			s.QueuedPeak = max(s.QueuedPeak, x.QueuedMax)
		}
		part := steady(r.taken, s.SteadyAfter)
		for _, f := range figures {
			s.Trends[f.name] = trendOf(part, f.value)
		}
	}
	return s
}
