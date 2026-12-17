package output

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/message"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

const (
	connectTimeout  = 10 * time.Second
	writeTimeout    = 10 * time.Second
	stopTimeout     = 2 * time.Second
	messageStreamID = 0x1000000
	dataChunkStream = 4

	// DefaultQueueSize holds about 5 s of 60 fps video with AAC audio.
	DefaultQueueSize = 512
)

// State is the connection state of an output.
type State string

// Output states.
const (
	StateStopped    State = "stopped"
	StateConnecting State = "connecting"
	StateConnected  State = "connected"
	StateRetrying   State = "retrying"
	StateFailed     State = "failed" // retry policy exhausted
)

// Policy controls reconnection.
type Policy struct {
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
	MaxAttempts    int         // consecutive failures before giving up; 0 retries forever
	TLSConfig      *tls.Config // for RTMPS; nil verifies against the system roots
}

// DefaultPolicy retries forever with exponential backoff.
func DefaultPolicy() Policy {
	return Policy{InitialBackoff: time.Second, MaxBackoff: 30 * time.Second}
}

// Status is a snapshot of one output. It never contains the stream key.
type Status struct {
	ID             string
	Name           string
	State          State
	ConnectedSince time.Time
	Connections    int // successful publishing sessions since start
	BytesSent      uint64
	BitrateBps     float64
	Queued         int
	Dropped        uint64
	LastError      string
}

// Output keeps one publishing session open to a destination.
type Output struct {
	dest   Destination
	policy Policy
	log    *slog.Logger
	queue  chan delay.Frame
	cancel context.CancelFunc
	done   chan struct{}

	mu          sync.Mutex
	status      Status
	waitKey     bool      // frames were dropped: resume at the next keyframe
	joining     bool      // new session: skip until its first keyframe
	offered     time.Time // last frame handed to this output, connected or not
	windowStart time.Time
	windowBytes uint64
}

// Start connects to the destination and keeps it connected until Stop.
func Start(dest Destination, policy Policy, queueSize int, log *slog.Logger) *Output {
	ctx, cancel := context.WithCancel(context.Background())
	o := &Output{
		dest:   dest,
		policy: policy,
		log:    log.With("destination", dest.Name),
		queue:  make(chan delay.Frame, queueSize),
		cancel: cancel,
		done:   make(chan struct{}),
		status: Status{ID: dest.ID, Name: dest.Name, State: StateConnecting},
	}
	go o.run(ctx)
	return o
}

const (
	silenceLimit = 5 * time.Second // shorter than the timeout of receivers
	silencePoll  = 100 * time.Millisecond
)

// Stop ends the session and waits for it to close.
func (o *Output) Stop() {
	o.cancel()
	<-o.done
}

// Push queues a frame without ever blocking. Frames are discarded while the
// output is not connected, or when it cannot keep up.
func (o *Output) Push(f delay.Frame) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.offered = time.Now()
	if o.status.State != StateConnected {
		return
	}
	if o.joining {
		// a session can only begin at a keyframe; this is not packet loss
		if !f.Packet.IsVideoKeyframe() {
			return
		}
		o.joining = false
	}
	if o.waitKey && !f.Packet.IsVideoKeyframe() {
		o.status.Dropped++
		return
	}
	select {
	case o.queue <- f:
		o.waitKey = false
	default:
		o.status.Dropped++
		o.waitKey = true
	}
}

// Flush discards queued frames and resumes at the next keyframe.
func (o *Output) Flush() {
	o.mu.Lock()
	defer o.mu.Unlock()

	for {
		select {
		case <-o.queue:
		default:
			o.joining = true
			return
		}
	}
}

// Status returns a snapshot.
func (o *Output) Status() Status {
	o.mu.Lock()
	defer o.mu.Unlock()

	s := o.status
	s.Queued = len(o.queue)
	if s.State != StateConnected || time.Since(o.windowStart) > 3*time.Second {
		s.BitrateBps = 0
	}
	return s
}

func (o *Output) setState(state State, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.status.State = state
	if err != nil {
		o.status.LastError = o.dest.redact(err.Error())
	}
	if state != StateConnected {
		o.status.ConnectedSince = time.Time{}
	}
}

func (o *Output) run(ctx context.Context) {
	defer close(o.done)

	failures := 0
	backoff := o.policy.InitialBackoff

	for {
		o.setState(StateConnecting, nil)
		connected, err := o.publish(ctx)
		if ctx.Err() != nil {
			o.setState(StateStopped, nil)
			return
		}

		if connected {
			failures = 0
			backoff = o.policy.InitialBackoff
		}
		failures++
		o.log.Warn("output disconnected", "error", o.dest.redact(err.Error()), "attempt", failures)

		if o.policy.MaxAttempts > 0 && failures >= o.policy.MaxAttempts {
			o.setState(StateFailed, err)
			return
		}
		o.setState(StateRetrying, err)

		select {
		case <-ctx.Done():
			o.setState(StateStopped, nil)
			return
		case <-time.After(backoff):
		}
		// a session with nothing to send is dropped by the server again and
		// again: wait for media before the next one
		for o.silent() {
			select {
			case <-ctx.Done():
				o.setState(StateStopped, nil)
				return
			case <-time.After(silencePoll):
			}
		}
		backoff = min(backoff*2, o.policy.MaxBackoff)
	}
}

// silent reports that media was flowing and has stopped, as when the source
// ended and the delayed rest has been delivered.
func (o *Output) silent() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return !o.offered.IsZero() && time.Since(o.offered) > silenceLimit
}

// publish runs one session. The first result reports whether it connected.
func (o *Output) publish(ctx context.Context) (bool, error) {
	u, err := o.dest.target()
	if err != nil {
		return false, err
	}

	client := &gortmplib.Client{URL: u, Publish: true, TLSConfig: o.policy.TLSConfig}
	connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := client.Initialize(connectCtx); err != nil {
		return false, fmt.Errorf("connect: %w", err)
	}
	defer client.Close()

	// a write blocked on a stalled server must not delay Stop
	stopClose := context.AfterFunc(ctx, func() { time.AfterFunc(stopTimeout, client.Close) })
	defer stopClose()

	// the server sends acknowledgements and pings that must be consumed
	readErr := make(chan error, 1)
	go func() {
		for {
			if _, err := client.Read(); err != nil {
				readErr <- err
				return
			}
		}
	}()

	o.connected()
	o.log.Info("output connected")

	s := &session{client: client}
	for {
		select {
		case <-ctx.Done():
			s.finish(o.dest.StreamKey)
			return true, ctx.Err()

		case err := <-readErr:
			return true, fmt.Errorf("connection lost: %w", err)

		case f := <-o.queue:
			if err := client.NetConn().SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
				return true, err
			}
			if err := s.write(f); err != nil {
				return true, fmt.Errorf("write: %w", err)
			}
			o.account(client.BytesSent())
		}
	}
}

func (o *Output) connected() {
	o.mu.Lock()
	defer o.mu.Unlock()

	// discard anything left from a previous session
	for len(o.queue) > 0 {
		<-o.queue
	}
	o.waitKey = false
	o.joining = true
	o.status.State = StateConnected
	o.status.ConnectedSince = time.Now()
	o.status.Connections++
	o.status.LastError = ""
	o.windowStart = time.Now()
	o.windowBytes = 0
}

func (o *Output) account(total uint64) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.status.BytesSent = total
	if elapsed := time.Since(o.windowStart); elapsed >= time.Second {
		o.status.BitrateBps = float64(total-o.windowBytes) * 8 / elapsed.Seconds()
		o.windowStart = time.Now()
		o.windowBytes = total
	}
}

// session writes frames to one connection, with timestamps starting at zero.
type session struct {
	client  *gortmplib.Client
	started bool
	base    time.Duration
	config  media.Config // parts already sent
}

func (s *session) write(f delay.Frame) error {
	p := f.Packet
	if !s.started {
		if !p.IsVideoKeyframe() {
			return nil
		}
		s.started = true
		s.base = f.DTS
	}
	if f.DTS < s.base {
		return nil
	}
	ts := f.DTS - s.base

	if err := s.writeConfig(p.Config, ts); err != nil {
		return err
	}

	switch p.Kind {
	case media.KindVideo:
		frameType := message.VideoFrameTypeInterFrame
		if p.Keyframe {
			frameType = message.VideoFrameTypeKeyFrame
		}
		return s.client.Write(&message.Video{
			ChunkStreamID:   message.VideoChunkStreamID,
			MessageStreamID: messageStreamID,
			DTS:             ts,
			PTSDelta:        p.PTSOffset,
			FrameType:       frameType,
			Codec:           message.CodecH264,
			PacketType:      message.VideoPacketTypeAU,
			AU:              p.Data,
		})

	case media.KindAudio:
		if p.Config == nil || p.Config.Audio == nil {
			return errors.New("audio packet without codec configuration")
		}
		msg := *p.Config.Audio
		msg.ChunkStreamID = message.AudioChunkStreamID
		msg.MessageStreamID = messageStreamID
		msg.DTS = ts
		msg.AACType = message.AudioAACTypeAU
		msg.AACConfig = nil
		msg.AU = p.Data
		return s.client.Write(&msg)
	}
	return nil
}

// writeConfig sends whatever part of the configuration changed.
func (s *session) writeConfig(c *media.Config, ts time.Duration) error {
	if c == nil {
		return nil
	}

	if c.Metadata != nil && c.Metadata != s.config.Metadata {
		msg := *c.Metadata
		msg.ChunkStreamID = dataChunkStream
		msg.MessageStreamID = messageStreamID
		if err := s.client.Write(&msg); err != nil {
			return err
		}
		s.config.Metadata = c.Metadata
	}

	if c.Video != nil && c.Video != s.config.Video {
		msg := *c.Video
		msg.ChunkStreamID = message.VideoChunkStreamID
		msg.MessageStreamID = messageStreamID
		msg.DTS = ts
		if err := s.client.Write(&msg); err != nil {
			return err
		}
		s.config.Video = c.Video
	}

	if c.Audio != nil && c.Audio != s.config.Audio {
		msg := *c.Audio
		msg.ChunkStreamID = message.AudioChunkStreamID
		msg.MessageStreamID = messageStreamID
		msg.DTS = ts
		if err := s.client.Write(&msg); err != nil {
			return err
		}
		s.config.Audio = c.Audio
	}

	return nil
}

// finish tells the server the broadcast ended on purpose. Errors are ignored
// because the connection is closed right after.
func (s *session) finish(streamKey string) {
	_ = s.client.NetConn().SetWriteDeadline(time.Now().Add(time.Second))
	_ = s.client.Write(&message.CommandAMF0{
		ChunkStreamID: 3,
		Name:          "FCUnpublish",
		CommandID:     6,
		Arguments:     []any{nil, streamKey},
	})
	_ = s.client.Write(&message.CommandAMF0{
		ChunkStreamID: 3,
		Name:          "deleteStream",
		CommandID:     7,
		Arguments:     []any{nil, float64(1)},
	})
}
