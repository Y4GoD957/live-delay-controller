// Package logring keeps the most recent log records in memory so the interface
// can show them. Records are whatever the application logs, which never
// includes stream keys or tokens.
package logring

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Entry is one log record.
type Entry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
	Details string    `json:"details,omitempty"`
}

// Ring stores the last entries.
type Ring struct {
	mu      sync.Mutex
	size    int
	entries []Entry
	notify  func(Entry)
}

// New returns a ring holding up to size entries.
func New(size int) *Ring {
	return &Ring{size: size}
}

// OnEntry registers a callback for every new entry. It must not block or log.
func (r *Ring) OnEntry(f func(Entry)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notify = f
}

// Entries returns the stored records, oldest first.
func (r *Ring) Entries() []Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Entry{}, r.entries...)
}

func (r *Ring) add(e Entry) {
	r.mu.Lock()
	r.entries = append(r.entries, e)
	if len(r.entries) > r.size {
		r.entries = append(r.entries[:0], r.entries[len(r.entries)-r.size:]...)
	}
	notify := r.notify
	r.mu.Unlock()

	if notify != nil {
		notify(e)
	}
}

// Handler records into the ring and passes everything on to next.
func (r *Ring) Handler(next slog.Handler) slog.Handler {
	return &handler{ring: r, next: next}
}

type handler struct {
	ring  *Ring
	next  slog.Handler
	attrs []slog.Attr
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *handler) Handle(ctx context.Context, record slog.Record) error {
	var details []string
	add := func(a slog.Attr) bool {
		details = append(details, a.Key+"="+a.Value.String())
		return true
	}
	for _, a := range h.attrs {
		add(a)
	}
	record.Attrs(add)
	h.ring.add(Entry{
		Time:    record.Time,
		Level:   record.Level.String(),
		Message: record.Message,
		Details: strings.Join(details, " "),
	})
	return h.next.Handle(ctx, record)
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &handler{ring: h.ring, next: h.next.WithAttrs(attrs), attrs: append(append([]slog.Attr{}, h.attrs...), attrs...)}
}

func (h *handler) WithGroup(name string) slog.Handler {
	return &handler{ring: h.ring, next: h.next.WithGroup(name), attrs: h.attrs}
}
