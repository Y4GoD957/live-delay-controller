// Package app wires the pipeline: ingest, buffer, delay engine and outputs.
package app

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/buffer"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/ingest"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
)

// retentionMargin keeps content slightly longer than the maximum delay so the
// keyframe needed for a cut is not evicted before it is due.
const retentionMargin = 15 * time.Second

// Options configures a pipeline.
type Options struct {
	Ingest    ingest.Config
	MaxDelay  time.Duration
	MaxBytes  int64
	Retry     output.Policy
	Logger    *slog.Logger
	OnIngest  func(*media.Packet) // optional observer of every lane, for tests
	QueueSize int

	Cover        delay.CoverFactory // transition screen; nil sends nothing instead
	StartupCover bool

	// Second adds a lane for another video, such as a vertical canvas. It takes
	// its own publisher on the listener given to RunLanes.
	Second bool
}

// Pipeline is a running delay controller.
type Pipeline struct {
	Buffer  *buffer.Buffer
	Engine  *Engines
	Ingest  *ingest.Server
	Outputs *Router
	Second  *Lane // nil unless asked for

	Logger *slog.Logger

	lastFrame atomic.Int64 // unix nanoseconds
}

// LastFrame returns when the engine last produced output, or the zero time.
func (p *Pipeline) LastFrame() time.Time {
	if n := p.lastFrame.Load(); n != 0 {
		return time.Unix(0, n)
	}
	return time.Time{}
}

// New builds a pipeline. Outputs start only after Outputs.Start.
func New(o Options) *Pipeline {
	buf := buffer.New(buffer.Limits{MaxAge: o.MaxDelay + retentionMargin, MaxBytes: o.MaxBytes})
	sink := func(p *media.Packet) {
		if o.OnIngest != nil {
			o.OnIngest(p)
		}
		buf.Append(p)
	}
	engine := delay.New(buf, o.MaxDelay, time.Now())
	engine.SetCover(o.Cover, o.StartupCover)
	p := &Pipeline{
		Buffer:  buf,
		Ingest:  ingest.New(o.Ingest, sink, o.Logger),
		Outputs: &Router{main: output.NewManager(o.Retry, o.Logger), second: output.NewManager(o.Retry, o.Logger), lane: o.Second},
		Logger:  o.Logger,
	}
	if o.Second {
		buf := buffer.New(buffer.Limits{MaxAge: o.MaxDelay + retentionMargin, MaxBytes: o.MaxBytes})
		engine := delay.New(buf, o.MaxDelay, time.Now())
		engine.SetCover(o.Cover, o.StartupCover)
		sink := func(m *media.Packet) {
			if o.OnIngest != nil {
				o.OnIngest(m)
			}
			buf.Append(m)
		}
		p.Second = &Lane{Buffer: buf, Engine: engine, Ingest: ingest.New(o.Ingest, sink, o.Logger)}
	}
	p.Engine = &Engines{main: engine, second: p.Second, mainActive: func(now time.Time) bool {
		return p.Ingest.Status().Publishing || now.Sub(p.LastFrame()) < recentOutput
	}}
	return p
}

// Run serves the ingest listener and paces output until ctx is cancelled, then
// stops all outputs.
func (p *Pipeline) Run(ctx context.Context, ln net.Listener) error {
	return p.RunLanes(ctx, ln, nil)
}

// RunLanes also serves the publisher of the second lane on second, which must be
// given when the pipeline has one.
func (p *Pipeline) RunLanes(ctx context.Context, ln, second net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		p.Engine.main.Run(ctx, func(f delay.Frame) {
			p.lastFrame.Store(time.Now().UnixNano())
			p.Outputs.Broadcast(f)
		})
	}()

	if l := p.Second; l != nil && second != nil {
		wg.Add(2)
		go func() {
			defer wg.Done()
			l.Engine.Run(ctx, func(f delay.Frame) {
				l.lastFrame.Store(time.Now().UnixNano())
				p.Outputs.second.Broadcast(f)
			})
		}()
		go func() {
			defer wg.Done()
			// the main video goes on if this one cannot be served
			if err := l.Ingest.Serve(ctx, second); err != nil && ctx.Err() == nil {
				p.Logger.Error("vertical video input stopped", "error", err)
			}
		}()
	}

	err := p.Ingest.Serve(ctx, ln)

	cancel()
	wg.Wait()
	p.Outputs.Stop()
	return err
}
