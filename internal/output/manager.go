package output

import (
	"errors"
	"log/slog"
	"slices"
	"sync"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
)

// ErrNotFound is returned for an unknown destination id.
var ErrNotFound = errors.New("destination not found")

type entry struct {
	dest Destination
	out  *Output // nil while not publishing
}

// Manager owns the set of destinations. Changing one never touches the others.
type Manager struct {
	policy Policy
	log    *slog.Logger

	mu      sync.Mutex
	entries []*entry
	running bool
}

// NewManager returns a stopped manager with no destinations.
func NewManager(policy Policy, log *slog.Logger) *Manager {
	return &Manager{policy: policy, log: log}
}

// Start publishes to every enabled destination.
func (m *Manager) Start() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.running = true
	for _, e := range m.entries {
		m.apply(e)
	}
}

// Stop ends every publishing session.
func (m *Manager) Stop() {
	m.mu.Lock()
	m.running = false
	var stopping []*Output
	for _, e := range m.entries {
		if e.out != nil {
			stopping = append(stopping, e.out)
			e.out = nil
		}
	}
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, o := range stopping {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o.Stop()
		}()
	}
	wg.Wait()
}

// Running reports whether outputs are started.
func (m *Manager) Running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// apply starts the output of e if it should be publishing.
func (m *Manager) apply(e *entry) {
	if m.running && e.dest.Enabled && e.out == nil {
		e.out = Start(e.dest, m.policy, DefaultQueueSize, m.log)
	}
}

func (m *Manager) index(id string) int {
	return slices.IndexFunc(m.entries, func(e *entry) bool { return e.dest.ID == id })
}

// Set adds a destination or replaces the one with the same id. A running output
// is restarted only if its settings actually changed.
func (m *Manager) Set(d Destination) error {
	if err := d.Validate(); err != nil {
		return err
	}

	m.mu.Lock()
	var old *Output
	if i := m.index(d.ID); i >= 0 {
		e := m.entries[i]
		if e.dest == d {
			m.mu.Unlock()
			return nil
		}
		old, e.out, e.dest = e.out, nil, d
	} else {
		m.entries = append(m.entries, &entry{dest: d})
	}
	m.mu.Unlock()

	// stop outside the lock so other destinations keep receiving frames
	if old != nil {
		old.Stop()
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.index(d.ID); i >= 0 {
		m.apply(m.entries[i])
	}
	return nil
}

// Remove deletes a destination and ends its session.
func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	i := m.index(id)
	if i < 0 {
		m.mu.Unlock()
		return ErrNotFound
	}
	out := m.entries[i].out
	m.entries = slices.Delete(m.entries, i, i+1)
	m.mu.Unlock()

	if out != nil {
		out.Stop()
	}
	return nil
}

// Destinations returns the configured destinations, including stream keys.
func (m *Manager) Destinations() []Destination {
	m.mu.Lock()
	defer m.mu.Unlock()

	ds := make([]Destination, len(m.entries))
	for i, e := range m.entries {
		ds[i] = e.dest
	}
	return ds
}

// Statuses returns the status of every destination in configuration order.
func (m *Manager) Statuses() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()

	ss := make([]Status, len(m.entries))
	for i, e := range m.entries {
		if e.out != nil {
			ss[i] = e.out.Status()
		} else {
			ss[i] = Status{ID: e.dest.ID, Name: e.dest.Name, State: StateStopped}
		}
	}
	return ss
}

// Flush discards what every output has queued but not sent, so that nothing
// released before a protection request is sent after it.
func (m *Manager) Flush() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, e := range m.entries {
		if e.out != nil {
			e.out.Flush()
		}
	}
}

// Broadcast offers a frame to every output without blocking.
func (m *Manager) Broadcast(f delay.Frame) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, e := range m.entries {
		if e.out != nil {
			e.out.Push(f)
		}
	}
}
