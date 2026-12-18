// Package control implements the user actions shared by the API, the global
// hotkeys and the interface.
package control

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/chat"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/obs"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
	"github.com/Y4GoD957/live-delay-controller/internal/slate"
	"github.com/Y4GoD957/live-delay-controller/internal/streamerbot"
	"github.com/Y4GoD957/live-delay-controller/internal/sysstats"
)

// ErrInvalid marks a request rejected because of its content.
var ErrInvalid = errors.New("invalid request")

// PlatformInput creates or updates a platform. An empty StreamKey on update
// keeps the stored one.
type PlatformInput struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	StreamKey string `json:"streamKey"`
	Enabled   bool   `json:"enabled"`
	Vertical  *bool  `json:"vertical,omitempty"` // omitted keeps what it was
}

// Controller owns the settings and drives the pipeline.
type Controller struct {
	pipeline *app.Pipeline
	secrets  secrets.Store
	path     string
	started  time.Time
	window   windowChannel
	commands commandSet
	chat     *chat.Hub

	bot         *streamerbot.Client
	botRevision string
	botRecent   []time.Time

	// applyHotkeys re-registers shortcuts and returns the ones that failed
	// read and written only by Sample
	audited        delayMark
	protectedSince time.Time

	applyHotkeys   func([]config.Hotkey) []string
	hotkeyProblems []string

	obs          *obs.Client
	armedByScene bool // protection was armed by a scene rule, not by the user

	mu   sync.Mutex
	cfg  config.Config
	last time.Duration // last non-zero delay, restored by toggle
	held bool          // the user stopped the outputs: do not restart them

	statsMu sync.Mutex
	stats   rates

	testMu sync.Mutex
	test   hotkeyTest
	// capture is until when the user is recording a shortcut
	capture time.Time
	// captured is the last registered shortcut pressed while recording
	captured string
}

type rates struct {
	at         time.Time
	cpu        time.Duration
	ingestIn   uint64
	cpuPercent float64
	memory     sysstats.Memory
	runtime    sysstats.Runtime
	allocRate  float64 // bytes per second
	objectRate float64 // allocations per second
	ingestBps  float64
}

// New loads the stored destinations into the pipeline. A platform whose stream
// key is missing is loaded with an empty key.
func New(p *app.Pipeline, cfg config.Config, path string, store secrets.Store) (*Controller, error) {
	cfg.Normalize()
	if cfg.Chat.History == 0 {
		cfg.Chat = config.DefaultChat()
	}
	c := &Controller{
		pipeline: p,
		secrets:  store,
		path:     path,
		started:  time.Now(),
		cfg:      cfg,
		last:     time.Duration(cfg.DefaultDelaySeconds) * time.Second,
	}
	c.obs = obs.New(c.sceneChanged, p.Logger)
	c.chat = chat.New(config.ChatPlatforms)
	c.chat.Configure(cfg.Chat.Enabled, cfg.Chat.History)
	c.bot = c.newStreamerbot()
	if err := c.connectStreamerbot(); err != nil {
		return nil, err
	}
	if err := c.connectOBS(); err != nil {
		return nil, err
	}
	for _, platform := range cfg.Platforms {
		key, err := store.Get(platform.ID)
		if err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return nil, err
		}
		if err := p.Outputs.Set(destination(platform, key)); err != nil {
			return nil, fmt.Errorf("platform %q: %w", platform.Name, err)
		}
	}
	return c, nil
}

func destination(p config.Platform, key string) output.Destination {
	return output.Destination{ID: p.ID, Name: p.Name, URL: p.URL, StreamKey: key, Enabled: p.Enabled, Vertical: p.Vertical}
}

// SetDelay requests a delay; zero returns to live.
func (c *Controller) SetDelay(d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setDelay(d)
}

// setDelay is the ordinary change of delay: under protection the engine only
// lets it raise what is held. c.mu is held.
func (c *Controller) setDelay(d time.Duration) error {
	now := time.Now()
	status := c.pipeline.Engine.Status(now)
	raising := status.Protection != delay.ProtectionDisabled && d > status.Requested && d <= c.pipeline.Engine.MaxDelay()
	if raising {
		// anything queued but unsent may be younger than the new delay
		c.pipeline.FlushUnsentYounger(d, now)
	}
	if err := c.pipeline.Engine.SetDelay(d, now); err != nil {
		return refusal(err)
	}
	if raising {
		c.armedByScene = false
	}
	if d > 0 {
		c.last = d
	}
	return nil
}

// refusal tells a change protection refused from one that makes no sense.
func refusal(err error) error {
	if errors.Is(err, delay.ErrWouldWeaken) {
		return fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	return fmt.Errorf("%w: %v", ErrInvalid, err)
}

// GoLive removes protection and returns to live. It is for a caller that asked
// for exactly that: the user confirming it, or a command allowed to.
func (c *Controller) GoLive() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.armedByScene = false
	c.pipeline.Engine.GoLive(time.Now())
	return nil
}

// ChangeProtection sets the delay protection holds, lower values included, for a
// caller that asked for exactly that.
func (c *Controller) ChangeProtection(d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d <= 0 {
		return fmt.Errorf("%w: protection needs a delay above zero", ErrInvalid)
	}
	c.armedByScene = false
	return c.protectWith(d, c.pipeline.Engine.ChangeProtection)
}

// Enable applies a delay of d, or the configured default when d is zero.
func (c *Controller) Enable(d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d == 0 {
		d = time.Duration(c.cfg.DefaultDelaySeconds) * time.Second
	}
	return c.setDelay(d)
}

// Disable returns to live. It is refused while protection is on.
func (c *Controller) Disable() error {
	return c.SetDelay(0)
}

// Protect arms stream sniping protection with a delay of d. When d is zero the
// current delay is kept, or the configured protection delay used. While it is on
// this raises it, never lowers it.
func (c *Controller) Protect(d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.protect(d); err != nil {
		return err
	}
	c.armedByScene = false
	return nil
}

func (c *Controller) protect(d time.Duration) error {
	return c.protectWith(d, c.pipeline.Engine.Protect)
}

func (c *Controller) protectWith(d time.Duration, arm func(time.Duration, time.Time) error) error {
	status := c.pipeline.Engine.Status(time.Now())
	if d == 0 {
		d = status.Requested
	}
	if d == 0 {
		d = time.Duration(c.cfg.ProtectionDelaySeconds) * time.Second
	}
	if d < 0 || d > c.pipeline.Engine.MaxDelay() {
		return fmt.Errorf("%w: delay out of range (maximum %v)", ErrInvalid, c.pipeline.Engine.MaxDelay())
	}
	// anything queued but unsent may be younger than the new delay
	c.pipeline.FlushUnsentYounger(d, time.Now())
	if err := arm(d, time.Now()); err != nil {
		return refusal(err)
	}
	c.last = d
	return nil
}

// Unprotect leaves protection and keeps the delay.
func (c *Controller) Unprotect() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.unprotect()
	return nil
}

// unprotect is Unprotect with c.mu held.
func (c *Controller) unprotect() {
	c.armedByScene = false
	c.pipeline.Engine.Unprotect(time.Now())
}

// ToggleProtection arms or leaves protection.
func (c *Controller) ToggleProtection() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pipeline.Engine.Status(time.Now()).Protection != delay.ProtectionDisabled {
		c.unprotect()
		return nil
	}
	c.armedByScene = false
	return c.protect(0)
}

// Transition returns the transition screen settings.
func (c *Controller) Transition() config.Transition {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Transition
}

// SetTransition saves and applies the transition screen settings.
func (c *Controller) SetTransition(t config.Transition, base ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if stale(base, c.cfg.Transition) {
		return ErrStale
	}

	next := c.cfg
	next.Transition = t
	if err := next.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	style, err := t.Style()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := config.Save(c.path, next); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	c.cfg = next
	c.pipeline.Engine.SetCover(app.SlateCover(style, c.pipeline.Logger), t.Startup)
	return nil
}

// TransitionPreview renders the screen described by t as a PNG.
func (c *Controller) TransitionPreview(t config.Transition) ([]byte, error) {
	style, err := t.Style()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	img, err := slate.Render(1280, 720, style, 2*time.Minute)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encode preview: %w", err)
	}
	return out.Bytes(), nil
}

// Toggle switches between live and the last delay used.
func (c *Controller) Toggle() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pipeline.Engine.Status(time.Now()).Requested > 0 {
		return c.setDelay(0)
	}
	return c.setDelay(c.last)
}

// StartOutputs begins publishing to the enabled platforms.
func (c *Controller) StartOutputs() {
	c.setHeld(false)
	c.pipeline.Outputs.Start()
}

// StopOutputs ends every publishing session. Automatic start stays off until
// StartOutputs is called or the incoming stream ends.
func (c *Controller) StopOutputs() {
	c.setHeld(true)
	c.pipeline.Outputs.Stop()
}

// HoldOutputs keeps the platforms from receiving anything, so the connection
// from OBS can be tried without going on air. It is refused while a broadcast
// runs, and releasing is refused while OBS sends video or delayed video is still
// coming out of the buffer, because either would start publishing without the
// user asking for it. The hold also ends by itself after
// the incoming stream stops.
func (c *Controller) HoldOutputs(hold bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case hold && c.pipeline.Outputs.Running():
		return fmt.Errorf("%w: a broadcast is on air", ErrInvalid)
	case !hold && c.held && (c.pipeline.Ingest.Status().Publishing || time.Since(c.pipeline.LastFrame()) < frameFresh):
		return fmt.Errorf("%w: stop the stream in OBS first", ErrInvalid)
	}
	c.held = hold
	return nil
}

func (c *Controller) outputsHeld() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.held
}

func (c *Controller) setHeld(held bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.held = held
}

// Platforms returns the configured platforms.
func (c *Controller) Platforms() []config.Platform {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.cfg.Platforms)
}

// HasStreamKey reports whether a key is stored, without returning it.
func (c *Controller) HasStreamKey(id string) bool {
	key, err := c.secrets.Get(id)
	return err == nil && key != ""
}

// AddPlatform creates a platform and returns it.
func (c *Controller) AddPlatform(in PlatformInput) (config.Platform, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return config.Platform{}, err
	}
	return c.save(hex.EncodeToString(raw[:]), in, true, nil)
}

// UpdatePlatform changes an existing platform.
// base, when given, is the Revision of the platform the input was made from.
func (c *Controller) UpdatePlatform(id string, in PlatformInput, base ...string) (config.Platform, error) {
	return c.save(id, in, false, base)
}

func (c *Controller) save(id string, in PlatformInput, create bool, base []string) (config.Platform, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	i := slices.IndexFunc(c.cfg.Platforms, func(p config.Platform) bool { return p.ID == id })
	if !create && i < 0 {
		return config.Platform{}, output.ErrNotFound
	}
	if !create && stale(base, c.cfg.Platforms[i]) {
		return config.Platform{}, ErrStale
	}

	p := config.Platform{ID: id, Name: strings.TrimSpace(in.Name), URL: strings.TrimSpace(in.URL), Enabled: in.Enabled}
	if in.Vertical != nil {
		p.Vertical = *in.Vertical
	} else if !create {
		p.Vertical = c.cfg.Platforms[i].Vertical
	}
	key := strings.TrimSpace(in.StreamKey)
	if key == "" && !create {
		stored, err := c.secrets.Get(id)
		if err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return config.Platform{}, err
		}
		key = stored
	}

	dest := destination(p, key)
	if err := dest.Validate(); err != nil {
		return config.Platform{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	if pointsAt(p.URL, c.cfg.IngestAddress) || c.cfg.Vertical.Enabled && pointsAt(p.URL, c.cfg.Vertical.Address) {
		return config.Platform{}, fmt.Errorf("%w: this destination is the application's own ingest, which would loop the stream", ErrInvalid)
	}
	if other := c.publishingTo(p, key); other != "" {
		return config.Platform{}, fmt.Errorf("%w: %q already sends to this server with this stream key; a platform takes one video at a time",
			ErrInvalid, other)
	}

	next := c.cfg
	next.Platforms = slices.Clone(c.cfg.Platforms)
	if create {
		next.Platforms = append(next.Platforms, p)
	} else {
		next.Platforms[i] = p
	}

	if strings.TrimSpace(in.StreamKey) != "" {
		if err := c.secrets.Set(id, key); err != nil {
			return config.Platform{}, err
		}
	}
	if err := config.Save(c.path, next); err != nil {
		return config.Platform{}, fmt.Errorf("save settings: %w", err)
	}
	c.cfg = next

	return p, c.pipeline.Outputs.Set(dest)
}

// TestPlatform checks that the server of a platform can be reached and returns
// how long connecting took.
func (c *Controller) TestPlatform(ctx context.Context, id string) (time.Duration, error) {
	for _, d := range c.pipeline.Outputs.Destinations() {
		if d.ID == id {
			return d.Probe(ctx, nil)
		}
	}
	return 0, output.ErrNotFound
}

// RemovePlatform deletes a platform and its stored stream key.
func (c *Controller) RemovePlatform(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	i := slices.IndexFunc(c.cfg.Platforms, func(p config.Platform) bool { return p.ID == id })
	if i < 0 {
		return output.ErrNotFound
	}
	next := c.cfg
	next.Platforms = slices.Delete(slices.Clone(c.cfg.Platforms), i, i+1)
	if err := config.Save(c.path, next); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	c.cfg = next

	return errors.Join(c.pipeline.Outputs.Remove(id), c.secrets.Delete(id))
}

// Sample refreshes rate metrics every second until ctx is cancelled.
func (c *Controller) Sample(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		c.sample(time.Now())
		c.recordDelay(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *Controller) sample(now time.Time) {
	cpu, memory, err := sysstats.Usage()
	in := c.pipeline.Ingest.Status().BytesReceived
	rt := sysstats.ReadRuntime()

	c.statsMu.Lock()
	defer c.statsMu.Unlock()

	if elapsed := now.Sub(c.stats.at); !c.stats.at.IsZero() && elapsed > 0 {
		if err == nil {
			c.stats.cpuPercent = float64(cpu-c.stats.cpu) / float64(elapsed) * 100
		}
		c.stats.allocRate = float64(rt.AllocatedBytes-c.stats.runtime.AllocatedBytes) / elapsed.Seconds()
		c.stats.objectRate = float64(rt.AllocatedObjects-c.stats.runtime.AllocatedObjects) / elapsed.Seconds()
		c.stats.ingestBps = 0
		if in >= c.stats.ingestIn {
			c.stats.ingestBps = float64(in-c.stats.ingestIn) * 8 / elapsed.Seconds()
		}
	}
	c.stats.at, c.stats.cpu, c.stats.ingestIn, c.stats.memory = now, cpu, in, memory
	c.stats.runtime = rt
}

// publishingTo names another enabled destination that would publish the same
// stream as p, or "". Two publishers of one stream make the platform drop one of
// them again and again, whichever video each sends.
func (c *Controller) publishingTo(p config.Platform, key string) string {
	if !p.Enabled || key == "" {
		return ""
	}
	at := streamAddress(p.URL)
	for _, o := range c.cfg.Platforms {
		if o.ID == p.ID || !o.Enabled || streamAddress(o.URL) != at {
			continue
		}
		if stored, err := c.secrets.Get(o.ID); err == nil && stored == key {
			return o.Name
		}
	}
	return ""
}

// streamAddress writes the ways of spelling one server alike.
func streamAddress(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	port := u.Port()
	if port == "" {
		port = "1935"
		if u.Scheme == "rtmps" {
			port = "443"
		}
	}
	// the ways of naming this computer are one server; other names are left as
	// written, since only a lookup could tell whether they are the same
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		host = "localhost"
	}
	return strings.ToLower(u.Scheme+"://"+net.JoinHostPort(host, port)) + strings.TrimRight(u.Path, "/")
}

// pointsAt reports whether a destination URL is the local address given.
func pointsAt(destination, address string) bool {
	u, err := url.Parse(destination)
	_, port, errAddress := net.SplitHostPort(address)
	if err != nil || errAddress != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	local := strings.EqualFold(u.Hostname(), "localhost") || ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
	at := u.Port()
	if at == "" && u.Scheme == "rtmp" {
		at = "1935"
	}
	return local && at == port
}
