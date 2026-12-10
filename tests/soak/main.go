// Command soak runs the application for a long time against local servers,
// changing the delay and injecting failures, and records what happened.
//
//	go build -o bin/ldc.exe ./cmd/ldc
//	go run ./tests/soak -duration 1h -out soak-1h
//
// Nothing leaves this computer. It needs FFmpeg.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	fakeKey = "soak-fake-key"
	// tolerance when comparing the enforced delay with the requested one
	tolerance = 0.1
)

type run struct {
	bin, dir  string
	ingest    string
	api       string
	token     string
	size      string
	bitrate   string
	engine    *exec.Cmd
	publisher *exec.Cmd

	stable, flaky, behind *sink
	network               *proxy
	platforms             []string

	start      time.Time
	events     *os.File
	samples    *os.File
	mu         sync.Mutex
	violations []string
	taken      []sample
}

type sample struct {
	Seconds    float64 `json:"seconds"`
	CPU        float64 `json:"cpuPercent"`
	Goroutines int     `json:"goroutines"`
	Handles    uint32  `json:"handles"`
	WorkingMB  float64 `json:"workingSetMB"`
	PrivateMB  float64 `json:"privateMB"`
	BufferSec  float64 `json:"bufferSeconds"`
	BufferMB   float64 `json:"bufferMB"`
	State      string  `json:"state"`
	Protection string  `json:"protection"`
	Requested  float64 `json:"requestedSeconds"`
	Applied    float64 `json:"appliedSeconds"`
	Dropped    uint64  `json:"stableDropped"`
	Clamps     uint64  `json:"timelineClamps"`
	Resyncs    uint64  `json:"bufferResyncs"`
}

type status struct {
	Delay struct {
		State, Protection                string
		RequestedSeconds, AppliedSeconds float64
		Covering                         bool
	}
	Buffer struct {
		Seconds float64
		Bytes   int64
	}
	Platforms []struct {
		ID, State   string
		Connections int
		Dropped     uint64
	}
	Metrics struct {
		CPUPercent                    float64
		Goroutines                    int
		TimelineClamps, BufferResyncs uint64
	}
}

func main() {
	duration := flag.Duration("duration", 30*time.Minute, "how long to run")
	bin := flag.String("bin", "bin/ldc.exe", "application to test")
	out := flag.String("out", "soak-results", "directory for the results")
	delays := flag.String("delays", "30,60,120,300", "delays to cycle through, in seconds")
	step := flag.Duration("step", time.Minute, "pause between injected events")
	size := flag.String("size", "1280x720", "published resolution")
	bitrate := flag.String("bitrate", "6M", "published video bit rate")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	passed, err := execute(ctx, *bin, *out, *delays, *size, *bitrate, *duration, *step)
	if err != nil {
		fmt.Fprintln(os.Stderr, "soak:", err)
		os.Exit(2)
	}
	if !passed {
		os.Exit(1)
	}
}

func execute(ctx context.Context, bin, out, delayList, size, bitrate string, duration, step time.Duration) (bool, error) {
	var delays []int
	for _, part := range strings.Split(delayList, ",") {
		d, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || d < 1 {
			return false, fmt.Errorf("bad delay %q", part)
		}
		delays = append(delays, d)
	}
	bin, err := filepath.Abs(bin)
	if err != nil {
		return false, err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return false, err
	}
	r := &run{bin: bin, dir: out, size: size, bitrate: bitrate}
	if err := r.setup(slices.Max(delays)); err != nil {
		r.teardown()
		return false, err
	}
	defer r.teardown()

	runCtx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		r.sampleLoop(runCtx)
	}()

	cycles := r.scenario(runCtx, delays, step)
	<-sampled
	interrupted := ctx.Err() != nil

	final := map[string]sinkStats{"stable": r.stable.stats(), "flaky": r.flaky.stats(), "behindProxy": r.behind.stats()}
	r.check(final)
	if !interrupted {
		r.restartEngine()
	}
	return r.report(duration, interrupted, cycles, delays, final)
}

func freeAddr() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer ln.Close()
	return ln.Addr().String(), nil
}

func (r *run) setup(maxDelay int) error {
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return err
	}
	var err error
	if r.events, err = os.Create(filepath.Join(r.dir, "events.log")); err != nil {
		return err
	}
	if r.samples, err = os.Create(filepath.Join(r.dir, "samples.csv")); err != nil {
		return err
	}
	fmt.Fprintln(r.samples, "seconds,cpuPercent,goroutines,handles,workingSetMB,privateMB,bufferSeconds,bufferMB,state,protection,requested,applied,stableDropped,clamps,resyncs")

	if r.ingest, err = freeAddr(); err != nil {
		return err
	}
	if r.api, err = freeAddr(); err != nil {
		return err
	}
	cfg := map[string]any{
		"ingestAddress": r.ingest, "apiAddress": r.api, "hotkeys": []any{},
		"maxDelaySeconds": maxDelay, "maxBufferMB": 2048, "defaultDelaySeconds": min(30, maxDelay),
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(r.dir, "config.json"), data, 0o600); err != nil {
		return err
	}

	if r.stable, err = startSink("stable", "127.0.0.1:0"); err != nil {
		return err
	}
	if r.flaky, err = startSink("flaky", "127.0.0.1:0"); err != nil {
		return err
	}
	if r.behind, err = startSink("behind", "127.0.0.1:0"); err != nil {
		return err
	}
	if r.network, err = startProxy(r.behind.addr); err != nil {
		return err
	}

	if err := r.startEngine(); err != nil {
		return err
	}
	for name, addr := range map[string]string{"stable": r.stable.addr, "flaky": r.flaky.addr, "network": r.network.ln.Addr().String()} {
		var created struct{ ID string }
		body := map[string]any{"name": name, "url": "rtmp://" + addr + "/live", "streamKey": fakeKey, "enabled": true}
		if err := r.call("POST", "platforms", body, &created); err != nil {
			return fmt.Errorf("add platform: %w", err)
		}
		r.platforms = append(r.platforms, created.ID)
		if name == "stable" {
			r.platforms[0], r.platforms[len(r.platforms)-1] = r.platforms[len(r.platforms)-1], r.platforms[0]
		}
	}
	r.start = time.Now()
	return r.startPublisher()
}

func (r *run) startEngine() error {
	r.engine = exec.Command(r.bin, "-config", filepath.Join(r.dir, "config.json"), "-no-tray", "-no-hotkeys")
	if err := r.engine.Start(); err != nil {
		return fmt.Errorf("start %s: %w", r.bin, err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		token, err := os.ReadFile(filepath.Join(r.dir, "api-token"))
		if err == nil {
			r.token = strings.TrimSpace(string(token))
			if err = r.call("GET", "health", nil, nil); err == nil {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the application did not start: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (r *run) startPublisher() error {
	r.publisher = exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-re",
		"-f", "lavfi", "-i", "testsrc2=size="+r.size+":rate=60",
		"-f", "lavfi", "-i", "anoisesrc=sample_rate=48000:amplitude=0.2",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-b:v", r.bitrate, "-minrate", r.bitrate, "-maxrate", r.bitrate, "-bufsize", r.bitrate,
		"-x264-params", "nal-hrd=cbr", "-g", "120", "-keyint_min", "120", "-sc_threshold", "0",
		"-c:a", "aac", "-b:a", "160k", "-ac", "2",
		"-f", "flv", "rtmp://"+r.ingest+"/live/soak")
	r.publisher.WaitDelay = 2 * time.Second
	return r.publisher.Start()
}

func stopProcess(c *exec.Cmd) {
	if c != nil && c.Process != nil {
		_ = c.Process.Kill()
		_ = c.Wait()
	}
}

func (r *run) teardown() {
	stopProcess(r.publisher)
	// removes the fake keys from the credential store
	for _, id := range r.platforms {
		if id == "" {
			continue
		}
		if err := r.call("DELETE", "platforms/"+id, nil, nil); err != nil {
			fmt.Fprintf(os.Stderr, "soak: could not remove test platform %s: %v\n", id, err)
		}
	}
	stopProcess(r.engine)
}

func (r *run) call(method, path string, body, result any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, "http://"+r.api+"/api/"+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	client := http.Client{Timeout: 10 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s", method, path, res.Status)
	}
	if result == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(result)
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

func (r *run) post(path string, body any) {
	if err := r.call("POST", path, body, nil); err != nil {
		r.violate("request %s failed: %v", path, err)
	}
}

// scenario repeats delay changes and failures until the time is up.
func (r *run) scenario(ctx context.Context, delays []int, step time.Duration) (cycles int) {
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	short := step / 4

	for i := 0; ctx.Err() == nil; i++ {
		d := delays[i%len(delays)]
		long := time.Duration(d)*time.Second + short

		steps := []func() bool{
			func() bool {
				r.event("delay %d s", d)
				r.post("delay/set", map[string]int{"seconds": d})
				return wait(max(step, long))
			},
			func() bool {
				r.event("destination goes down for %v", short)
				r.flaky.down()
				ok := wait(short)
				if err := r.flaky.up(); err != nil {
					r.violate("test server restart: %v", err)
				}
				return ok && wait(step)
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
				r.network.reset()
				return wait(step)
			},
			func() bool {
				r.event("protection %d s", d)
				r.post("protection/enable", map[string]int{"seconds": d})
				return wait(long)
			},
			func() bool {
				r.event("publisher disconnects for 10 s")
				stopProcess(r.publisher)
				ok := wait(10 * time.Second)
				if err := r.startPublisher(); err != nil {
					r.violate("publisher restart: %v", err)
				}
				return ok && wait(max(step, long))
			},
			func() bool {
				r.event("delay beyond the maximum is refused")
				if err := r.call("POST", "delay/set", map[string]int{"seconds": 100000}, nil); err == nil {
					r.violate("a delay above the maximum was accepted")
				}
				r.event("return to live")
				r.post("delay/disable", nil)
				return wait(step)
			},
		}
		for _, s := range steps {
			if !s() {
				return cycles
			}
		}
		cycles++
	}
	return cycles
}

func (r *run) sampleLoop(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			r.sampleOnce()
		}
	}
}

func (r *run) sampleOnce() {
	var st status
	if err := r.call("GET", "status", nil, &st); err != nil {
		r.violate("the application stopped answering: %v", err)
		return
	}
	handles, working, private, err := processUsage(r.engine.Process.Pid)
	if err != nil {
		r.violate("process figures: %v", err)
	}
	s := sample{
		Seconds: time.Since(r.start).Seconds(), CPU: st.Metrics.CPUPercent,
		Goroutines: st.Metrics.Goroutines, Handles: handles,
		WorkingMB: float64(working) / (1 << 20), PrivateMB: float64(private) / (1 << 20),
		BufferSec: st.Buffer.Seconds, BufferMB: float64(st.Buffer.Bytes) / (1 << 20),
		State: st.Delay.State, Protection: st.Delay.Protection,
		Requested: st.Delay.RequestedSeconds, Applied: st.Delay.AppliedSeconds,
		Clamps: st.Metrics.TimelineClamps, Resyncs: st.Metrics.BufferResyncs,
	}
	for _, p := range st.Platforms {
		if len(r.platforms) > 0 && p.ID == r.platforms[0] {
			s.Dropped = p.Dropped
		}
	}
	if (s.Protection == "protected" || s.Protection == "degraded") && !st.Delay.Covering && s.Applied < s.Requested-tolerance {
		r.violate("%s with %.2f s applied of %.0f s requested", s.Protection, s.Applied, s.Requested)
	}
	r.taken = append(r.taken, s)
	fmt.Fprintf(r.samples, "%.0f,%.1f,%d,%d,%.1f,%.1f,%.1f,%.1f,%s,%s,%.0f,%.2f,%d,%d,%d\n",
		s.Seconds, s.CPU, s.Goroutines, s.Handles, s.WorkingMB, s.PrivateMB, s.BufferSec, s.BufferMB,
		s.State, s.Protection, s.Requested, s.Applied, s.Dropped, s.Clamps, s.Resyncs)
}

func (r *run) check(sinks map[string]sinkStats) {
	for name, s := range sinks {
		if s.Backwards > 0 {
			r.violate("%s: %d packets with a decoding timestamp that did not increase", name, s.Backwards)
		}
		if s.Packets == 0 {
			r.violate("%s received nothing", name)
		}
	}
	if n := sinks["stable"].Sessions; n != 1 {
		r.violate("the healthy destination was connected %d times, want 1", n)
	}
	if n := len(r.taken); n > 0 && r.taken[n-1].Dropped > 0 {
		r.violate("the healthy destination lost %d packets", r.taken[n-1].Dropped)
	}
}

// restartEngine kills the application and checks that it resumes publishing.
func (r *run) restartEngine() {
	r.event("application killed and started again")
	before := r.stable.stats().Packets
	stopProcess(r.publisher)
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
	if r.stable.stats().Packets <= before {
		r.violate("publishing did not resume after a restart")
	}
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return values[len(values)/2]
}

// trend compares the first and last quarter of a figure.
type trend struct {
	First float64 `json:"firstQuarterMedian"`
	Last  float64 `json:"lastQuarterMedian"`
	Peak  float64 `json:"peak"`
}

func trendOf(samples []sample, value func(sample) float64) trend {
	var all []float64
	for _, s := range samples {
		all = append(all, value(s))
	}
	if len(all) == 0 {
		return trend{}
	}
	q := max(len(all)/4, 1)
	return trend{
		First: median(slices.Clone(all[:q])),
		Last:  median(slices.Clone(all[len(all)-q:])),
		Peak:  slices.Max(all),
	}
}

func (r *run) report(requested time.Duration, interrupted bool, cycles int, delays []int, sinks map[string]sinkStats) (bool, error) {
	r.mu.Lock()
	violations := append([]string{}, r.violations...)
	r.mu.Unlock()

	ran := time.Duration(0)
	if n := len(r.taken); n > 0 {
		ran = time.Duration(r.taken[n-1].Seconds) * time.Second
	}
	// resources are compared once the buffer is full
	steady := r.taken
	if i := slices.IndexFunc(steady, func(s sample) bool { return s.Seconds > float64(slices.Max(delays)) }); i > 0 {
		steady = steady[i:]
	}
	trends := map[string]trend{
		"goroutines":   trendOf(steady, func(s sample) float64 { return float64(s.Goroutines) }),
		"handles":      trendOf(steady, func(s sample) float64 { return float64(s.Handles) }),
		"workingSetMB": trendOf(steady, func(s sample) float64 { return s.WorkingMB }),
		"privateMB":    trendOf(steady, func(s sample) float64 { return s.PrivateMB }),
		"cpuPercent":   trendOf(steady, func(s sample) float64 { return s.CPU }),
	}
	var clamps, resyncs uint64
	if n := len(r.taken); n > 0 {
		clamps, resyncs = r.taken[n-1].Clamps, r.taken[n-1].Resyncs
	}
	passed := len(violations) == 0 && !interrupted

	summary := map[string]any{
		"passed": passed, "interrupted": interrupted,
		"requestedDuration": requested.String(), "sampledDuration": ran.String(),
		"completeCycles": cycles, "delaysSeconds": delays,
		"video": r.size + "@60 " + r.bitrate, "sinks": sinks, "trends": trends,
		"timelineClamps": clamps, "bufferResyncs": resyncs, "violations": violations,
	}
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(r.dir, "summary.json"), data, 0o600); err != nil {
		return false, err
	}

	var md strings.Builder
	result := "PASSED"
	if !passed {
		result = "FAILED"
	}
	if interrupted {
		result = "INTERRUPTED"
	}
	fmt.Fprintf(&md, "# Soak run: %s\n\n", result)
	fmt.Fprintf(&md, "- Duration: %v (requested %v)\n- Video: %s@60, %s\n- Delays: %v s\n- Complete scenario cycles: %d\n- Timeline repairs: %d clamps, %d resyncs\n\n",
		ran, requested, r.size, r.bitrate, delays, cycles, clamps, resyncs)
	md.WriteString("| Destination | Sessions | Packets | DTS violations |\n|---|---|---|---|\n")
	for _, name := range []string{"stable", "flaky", "behindProxy"} {
		s := sinks[name]
		fmt.Fprintf(&md, "| %s | %d | %d | %d |\n", name, s.Sessions, s.Packets, s.Backwards)
	}
	md.WriteString("\n| Figure (buffer full) | First quarter | Last quarter | Peak |\n|---|---|---|---|\n")
	for _, name := range []string{"cpuPercent", "workingSetMB", "privateMB", "goroutines", "handles"} {
		t := trends[name]
		fmt.Fprintf(&md, "| %s | %.1f | %.1f | %.1f |\n", name, t.First, t.Last, t.Peak)
	}
	md.WriteString("\nCPU is percent of one logical processor. Packet loss is only approximated by\nlatency, stalls, throttling and resets.\n")
	if len(violations) > 0 {
		md.WriteString("\n## Violations\n\n")
		for _, v := range violations {
			md.WriteString("- " + v + "\n")
		}
	}
	if err := os.WriteFile(filepath.Join(r.dir, "summary.md"), []byte(md.String()), 0o600); err != nil {
		return false, err
	}
	fmt.Println("\n" + md.String())
	return passed, errors.Join(r.events.Sync(), r.samples.Sync())
}
