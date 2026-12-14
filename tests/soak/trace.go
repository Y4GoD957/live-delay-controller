package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"fmt"
	"hash/maphash"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bluenviron/gortmplib/pkg/bytecounter"
	"github.com/bluenviron/gortmplib/pkg/message"
)

// The trace records, with -trace, what is needed to say where a timing
// deviation came from. It only observes: nothing it measures decides whether a
// run passes.
//
// The publisher reaches the application through a relay, which notes when each
// packet was handed over (the ingest) and how long the application took to
// accept it. A destination finds the same audio packet by its content, which the
// noise source makes unique, and so measures how old the media it receives is.
const (
	ingestName = "ingest"
	// deviations of these streams deeper than this are dumped packet by packet
	dumpEnter = time.Second
	dumpLeave = 250 * time.Millisecond
	dumpLead  = 3 * time.Second
	maxDumps  = 40
	ringSize  = 1 << 16 // about two minutes of packets of all streams
	// buffered between the relay and its parser before the parser gives up
	tapQueue = 1024
)

type packetRecord struct {
	at, dts, drift, age time.Duration // age is negative when unknown
	stream              string
	video               bool
}

// second accumulates what one stream did since the last row.
type second struct {
	packets, unmatched           int
	driftMin, driftMax           time.Duration
	ageMin, ageMax               time.Duration
	gap, skew                    time.Duration
	drifted, aged                bool
	forwardBlocked, forwardBytes time.Duration // ingest: waiting for the application
}

// peak is the largest value of one measure and when it happened.
type peak struct {
	MS      int64   `json:"ms"`
	Seconds float64 `json:"atSeconds"`
	Wall    string  `json:"atWall,omitempty"`
	DTSMS   int64   `json:"dtsMS"`
}

type streamTrace struct {
	sec      second
	last     time.Duration // arrival of the previous packet
	seen     bool
	Sessions int  `json:"sessions"`
	Behind   peak `json:"furthestBehind"`
	Ahead    peak `json:"furthestAhead"`
	Skew     peak `json:"widestAudioVideoGap"`
	Gap      peak `json:"longestSilence"`
	// Margin is the youngest media received under steady protection, as its age
	// less the requested delay; negative is younger than protected
	Margin          int64 `json:"minProtectedAgeLessRequestedMS"`
	MarginedSeconds int   `json:"protectedSecondsMeasured"`
	outSince        time.Duration
	out             bool
}

type traceSummary struct {
	Streams          map[string]streamTrace `json:"streams"`
	HarnessStall     peak                   `json:"longestHarnessStall"`
	ForwardBlocked   peak                   `json:"longestWaitForApplication"`
	ClockJump        peak                   `json:"largestWallClockJump"`
	Dumps            int                    `json:"deviationDumps"`
	IngestParseError string                 `json:"ingestParseError,omitempty"`
}

type pendingDump struct {
	stream string
	from   time.Duration
}

type trace struct {
	start time.Time
	dir   string
	note  func(format string, args ...any)
	seed  maphash.Seed
	keep  time.Duration // how long an arrival is remembered

	mu       sync.Mutex
	arrivals map[uint64]time.Duration
	order    []struct {
		hash uint64
		at   time.Duration
	}
	ring    []packetRecord
	next    int
	streams map[string]*streamTrace
	pending []pendingDump
	total   traceSummary
	harness time.Duration // longest stall since the last row
	// the delay protected at the previous row, zero when not steadily protected
	protected float64

	ln    net.Listener
	rows  *csv.Writer
	file  *os.File
	names []string
}

func newTrace(dir string, start time.Time, keep time.Duration, names []string, note func(string, ...any)) (*trace, error) {
	t := &trace{start: start, dir: dir, note: note, seed: maphash.MakeSeed(), keep: keep,
		arrivals: map[uint64]time.Duration{}, ring: make([]packetRecord, ringSize),
		streams: map[string]*streamTrace{}, names: append([]string{ingestName}, names...)}
	for _, n := range t.names {
		t.streams[n] = &streamTrace{}
	}
	var err error
	if t.file, err = os.Create(filepath.Join(dir, "timeline.csv")); err != nil {
		return nil, err
	}
	t.rows = csv.NewWriter(t.file)
	return t, nil
}

func (t *trace) since() time.Duration { return time.Since(t.start) }

func (t *trace) wall(at time.Duration) string {
	return t.start.Add(at).Format("2006-01-02T15:04:05.000Z07:00")
}

func (t *trace) raise(p *peak, v, at, dts time.Duration) {
	if v.Milliseconds() > p.MS {
		*p = peak{MS: v.Milliseconds(), Seconds: at.Seconds(), Wall: t.wall(at), DTSMS: dts.Milliseconds()}
	}
}

func (t *trace) session(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s := t.streams[name]; s != nil {
		s.Sessions++
		s.seen = false
	}
}

// packet records one packet of a stream. The payload is only given for audio.
func (t *trace) packet(name string, video bool, dts, drift, skew time.Duration, audio []byte) {
	var hash uint64
	if audio != nil {
		hash = maphash.Bytes(t.seed, audio)
	}
	at := t.since()

	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.streams[name]
	if s == nil {
		return
	}
	age := time.Duration(-1)
	switch {
	case audio == nil:
	case name == ingestName:
		t.arrivals[hash] = at
		t.order = append(t.order, struct {
			hash uint64
			at   time.Duration
		}{hash, at})
		for len(t.order) > 0 && at-t.order[0].at > t.keep {
			if t.arrivals[t.order[0].hash] == t.order[0].at {
				delete(t.arrivals, t.order[0].hash)
			}
			t.order = t.order[1:]
		}
	default:
		if first, ok := t.arrivals[hash]; ok {
			age = at - first
		} else {
			s.sec.unmatched++
		}
	}

	s.sec.packets++
	if s.seen {
		gap := at - s.last
		s.sec.gap = max(s.sec.gap, gap)
		t.raise(&s.Gap, gap, at, dts)
	}
	s.last, s.seen = at, true
	s.sec.skew = max(s.sec.skew, skew.Abs())
	t.raise(&s.Skew, skew.Abs(), at, dts)
	if age >= 0 {
		if !s.sec.aged {
			s.sec.ageMin, s.sec.ageMax, s.sec.aged = age, age, true
		}
		s.sec.ageMin, s.sec.ageMax = min(s.sec.ageMin, age), max(s.sec.ageMax, age)
	}
	if video {
		if !s.sec.drifted {
			s.sec.driftMin, s.sec.driftMax, s.sec.drifted = drift, drift, true
		}
		s.sec.driftMin, s.sec.driftMax = min(s.sec.driftMin, drift), max(s.sec.driftMax, drift)
		t.raise(&s.Behind, -drift, at, dts)
		t.raise(&s.Ahead, drift, at, dts)
		if name == ingestName || strings.HasPrefix(name, "healthy") {
			switch {
			case !s.out && drift.Abs() > dumpEnter:
				s.out, s.outSince = true, at
			case s.out && drift.Abs() < dumpLeave:
				s.out = false
				t.pending = append(t.pending, pendingDump{name, s.outSince - dumpLead})
			}
		}
	}
	t.ring[t.next%ringSize] = packetRecord{at: at, dts: dts, drift: drift, age: age, stream: name, video: video}
	t.next++
}

// forwarded records how long the application took to accept publisher bytes.
func (t *trace) forwarded(took time.Duration) {
	at := t.since()
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.streams[ingestName]
	s.sec.forwardBlocked = max(s.sec.forwardBlocked, took)
	t.raise(&t.total.ForwardBlocked, took, at, 0)
}

// listen starts the relay in front of the application's ingest.
func (t *trace) listen(target string) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	t.ln = ln
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", target)
			if err != nil {
				in.Close()
				continue
			}
			t.relay(in, out)
		}
	}()
	return ln.Addr().String(), nil
}

type chunkReader struct {
	chunks <-chan []byte
	rest   []byte
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if len(c.rest) == 0 {
		next, ok := <-c.chunks
		if !ok {
			return 0, io.EOF
		}
		c.rest = next
	}
	n := copy(p, c.rest)
	c.rest = c.rest[n:]
	return n, nil
}

func (t *trace) relay(in, out net.Conn) {
	chunks := make(chan []byte, tapQueue)
	t.session(ingestName)
	go t.parse(chunks)
	go func() {
		_, _ = io.Copy(in, out)
		in.Close()
	}()
	go func() {
		defer out.Close()
		defer in.Close()
		open := true
		defer func() {
			if open {
				close(chunks)
			}
		}()
		buf := make([]byte, 32<<10)
		for {
			n, err := in.Read(buf)
			if n > 0 {
				if open {
					select {
					case chunks <- append([]byte(nil), buf[:n]...):
					default: // never hold the media back for the diagnostics
						open = false
						close(chunks)
						t.parseFailed("the parser fell behind")
					}
				}
				before := time.Now()
				if _, werr := out.Write(buf[:n]); werr != nil {
					return
				}
				t.forwarded(time.Since(before))
			}
			if err != nil {
				return
			}
		}
	}()
}

func (t *trace) parseFailed(reason string) {
	t.mu.Lock()
	t.total.IngestParseError = reason
	t.mu.Unlock()
	if t.note != nil {
		t.note("trace: the ingest is no longer read: %s", reason)
	}
}

// parse reads the RTMP messages a publisher sends.
func (t *trace) parse(chunks <-chan []byte) {
	defer func() {
		for range chunks { // drain
		}
	}()
	source := bufio.NewReader(&chunkReader{chunks: chunks})
	// version byte and the two handshake blocks
	if _, err := io.CopyN(io.Discard, source, 1+1536+1536); err != nil {
		return
	}
	count := bytecounter.NewReader(source)
	reader := &message.Reader{BR: count, BCR: count, OnAckNeeded: func(uint32) error { return nil }}
	reader.Initialize()
	var pace pacer
	var skew skewMeter
	var drift time.Duration
	for {
		msg, err := reader.Read()
		if err != nil {
			// the publisher is killed in the middle of the stream on purpose
			if err != io.EOF && err != io.ErrUnexpectedEOF {
				t.parseFailed(err.Error())
			}
			return
		}
		switch m := msg.(type) {
		case *message.Video:
			if m.PacketType != message.VideoPacketTypeAU {
				continue
			}
			drift = pace.drift(m.DTS, time.Now())
			skew.add(true, m.DTS)
			t.packet(ingestName, true, m.DTS, drift, skew.last, nil)
		case *message.Audio:
			if m.AACType != message.AudioAACTypeAU {
				continue
			}
			skew.add(false, m.DTS)
			t.packet(ingestName, false, m.DTS, drift, skew.last, m.AU)
		}
	}
}

// traced is what one row takes from the rest of the run.
type traced struct {
	State, Protection string
	Requested         float64
	Applied           float64
	Covering          bool
	APIMillis         float64
	Dropped           uint64
	HealthyDropped    uint64
	SystemCPU         float64 // percent of all processors
	AppCPU            float64 // percent of one processor
	PublisherCPU      float64
	SelfCPU           float64
	AvailableMB       float64
	Backwards         int
	OffGrid           int
	SharedSlots       int
	DecoderLogBytes   int64
}

var runColumns = []string{"seconds", "wall", "state", "protection", "requested", "applied", "covering",
	"apiMillis", "dropped", "healthyDropped", "systemCPU", "appCPU", "publisherCPU", "harnessCPU", "availableMB",
	"dtsViolations", "offGrid", "sharedSlots", "decoderLogBytes", "harnessStallMS", "waitForAppMS"}

var streamColumns = []string{"packets", "silenceMS", "driftMinMS", "driftMaxMS", "avGapMS", "ageMinMS", "ageMaxMS", "unmatched"}

func (t *trace) header() error {
	columns := append([]string{}, runColumns...)
	for _, n := range t.names {
		for _, c := range streamColumns {
			columns = append(columns, n+"."+c)
		}
	}
	return t.rows.Write(columns)
}

func ms(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) }

// row writes what happened since the previous row.
func (t *trace) row(x traced) {
	at := t.since()
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

	t.mu.Lock()
	// only a second protected at both ends: the status is read once a row, so
	// the second of a change holds packets of before and after it
	var protected float64
	if x.Protection == "protected" && !x.Covering {
		protected = x.Requested
	}
	steady := protected > 0 && protected == t.protected
	t.protected = protected
	out := []string{num(at.Seconds()), t.wall(at), x.State, x.Protection, num(x.Requested),
		strconv.FormatFloat(x.Applied, 'f', 3, 64), strconv.FormatBool(x.Covering), num(x.APIMillis),
		fmt.Sprint(x.Dropped), fmt.Sprint(x.HealthyDropped), num(x.SystemCPU), num(x.AppCPU), num(x.PublisherCPU),
		num(x.SelfCPU), num(x.AvailableMB), fmt.Sprint(x.Backwards), fmt.Sprint(x.OffGrid), fmt.Sprint(x.SharedSlots),
		fmt.Sprint(x.DecoderLogBytes), ms(t.harness), ms(t.streams[ingestName].sec.forwardBlocked)}
	t.harness = 0
	for _, n := range t.names {
		s := t.streams[n]
		c := s.sec
		cells := []string{strconv.Itoa(c.packets), ms(c.gap), "", "", ms(c.skew), "", "", strconv.Itoa(c.unmatched)}
		if c.drifted {
			cells[2], cells[3] = ms(c.driftMin), ms(c.driftMax)
		}
		if c.aged {
			cells[5], cells[6] = ms(c.ageMin), ms(c.ageMax)
		}
		out = append(out, cells...)
		if c.aged && steady {
			margin := (c.ageMin - time.Duration(protected*float64(time.Second))).Milliseconds()
			if s.MarginedSeconds == 0 || margin < s.Margin {
				s.Margin = margin
			}
			s.MarginedSeconds++
		}
		s.sec = second{}
	}
	pending := t.pending
	t.pending = nil
	t.mu.Unlock()

	_ = t.rows.Write(out)
	t.rows.Flush() // a partial trace survives an interrupted run
	for _, p := range pending {
		t.dump(p)
	}
}

// dump writes the packets around one deviation.
func (t *trace) dump(p pendingDump) {
	t.mu.Lock()
	if t.total.Dumps >= maxDumps {
		t.mu.Unlock()
		return
	}
	t.total.Dumps++
	number := t.total.Dumps
	var records []packetRecord
	for i := max(t.next-ringSize, 0); i < t.next; i++ {
		if r := t.ring[i%ringSize]; r.at >= p.from {
			records = append(records, r)
		}
	}
	t.mu.Unlock()

	var b strings.Builder
	b.WriteString("seconds,stream,kind,dtsMS,driftMS,ageMS\n")
	for _, r := range records {
		kind, age := "audio", ""
		if r.video {
			kind = "video"
		}
		if r.age >= 0 {
			age = ms(r.age)
		}
		fmt.Fprintf(&b, "%.3f,%s,%s,%s,%s,%s\n", r.at.Seconds(), r.stream, kind, ms(r.dts), ms(r.drift), age)
	}
	path := filepath.Join(t.dir, fmt.Sprintf("deviation-%02d-%s.csv", number, p.stream))
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil && t.note != nil {
		t.note("trace: deviation not saved: %v", err)
	}
}

// heartbeat notices when this process stops running, which makes every packet
// look late whatever the application did, and when the wall clock jumps, as
// after the computer sleeps.
func (t *trace) heartbeat(ctx context.Context) {
	const every = 50 * time.Millisecond
	tick := time.NewTicker(every)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		now := time.Now()
		gap := now.Sub(last)
		// Round(0) drops the monotonic reading
		jump := (now.Round(0).Sub(last.Round(0)) - gap).Abs()
		last = now
		at := t.since()
		t.mu.Lock()
		if gap > every {
			t.harness = max(t.harness, gap)
			t.raise(&t.total.HarnessStall, gap, at, 0)
		}
		t.raise(&t.total.ClockJump, jump, at, 0)
		t.mu.Unlock()
	}
}

func (t *trace) summary() *traceSummary {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.total
	s.Streams = map[string]streamTrace{}
	for n, v := range t.streams {
		s.Streams[n] = *v
	}
	return &s
}

// close writes the deviations still open and ends the relay.
func (t *trace) close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	pending := t.pending
	t.pending = nil
	for n, s := range t.streams {
		if s.out {
			pending = append(pending, pendingDump{n, s.outSince - dumpLead})
		}
	}
	t.mu.Unlock()
	for _, p := range pending {
		t.dump(p)
	}
	if t.ln != nil {
		t.ln.Close()
	}
	t.rows.Flush()
	_ = t.file.Close()
}

// startTrace relays the publisher through the trace and records the
// destinations.
func (r *run) startTrace() error {
	names := make([]string, 0, len(r.destinations))
	for _, d := range r.destinations {
		names = append(names, d.name)
	}
	keep := time.Duration(r.o.MaxDelay)*time.Second + 2*time.Minute
	t, err := newTrace(r.o.Out, r.start, keep, names, r.event)
	if err != nil {
		return err
	}
	if err := t.header(); err != nil {
		return err
	}
	if r.feed, err = t.listen(r.ingest); err != nil {
		return err
	}
	for _, d := range r.destinations {
		d.server.mu.Lock()
		d.server.trace = t
		d.server.mu.Unlock()
	}
	r.trace = t
	return nil
}

// traceLoop writes one row a second.
func (r *run) traceLoop(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	cpu := map[string]time.Duration{}
	var lastBusy, lastTotal time.Duration
	last := time.Now()
	var broken [3]int
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		var x traced
		var st status
		asked := time.Now()
		if err := r.call("GET", "status", nil, &st); err == nil {
			x.State, x.Protection, x.Covering = st.Delay.State, st.Delay.Protection, st.Delay.Covering
			x.Requested, x.Applied = st.Delay.RequestedSeconds, st.Delay.AppliedSeconds
			for _, p := range st.Platforms {
				x.Dropped += p.Dropped
				if strings.HasPrefix(r.platforms[p.ID], "healthy") {
					x.HealthyDropped += p.Dropped
				}
			}
		}
		x.APIMillis = float64(time.Since(asked).Microseconds()) / 1000

		elapsed := time.Since(last)
		last = time.Now()
		share := func(who string, pids ...int) float64 {
			var sum time.Duration
			for _, pid := range pids {
				u, _ := processUsage(pid) // it may just have exited
				sum += u.CPU
			}
			used := sum - cpu[who]
			cpu[who] = sum
			return max(100*used.Seconds()/elapsed.Seconds(), 0)
		}
		r.mu.Lock()
		engine, publisher := r.engine, r.publisher
		r.mu.Unlock()
		x.AppCPU = share("app", engine.Process.Pid)
		if publisher != nil && publisher.Process != nil {
			x.PublisherCPU = share("publisher", descendants(publisher.Process.Pid)...)
		}
		x.SelfCPU = share("harness", os.Getpid())
		if busy, total, err := processorTimes(); err == nil && total > lastTotal {
			x.SystemCPU = 100 * float64(busy-lastBusy) / float64(total-lastTotal)
			lastBusy, lastTotal = busy, total
		}
		if m, err := systemMemory(); err == nil {
			x.AvailableMB = m.AvailableMB
		}
		for _, d := range r.destinations {
			s := d.server.stats()
			x.Backwards += s.Backwards
			x.OffGrid += s.OffGrid
			x.SharedSlots += s.SharedSlots
		}
		for i, v := range []int{x.Backwards, x.OffGrid, x.SharedSlots} {
			if v > broken[i] && broken[i] == 0 {
				r.event("first %s: %d", []string{"DTS violation", "step off the frame grid", "shared frame slot"}[i], v)
			}
			broken[i] = v
		}
		if info, err := os.Stat(r.file("decoder.log")); err == nil {
			x.DecoderLogBytes = info.Size()
		}
		r.trace.row(x)
	}
}
