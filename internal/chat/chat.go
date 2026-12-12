// Package chat is the optional unified chat: messages from several platforms in
// one bounded feed. It is read only, kept in memory and independent of the media
// path, and nothing of it is ever logged or written to disk.
package chat

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Message is one chat line. Text and author are untrusted: they must only ever
// be shown as text.
type Message struct {
	Seq      uint64    `json:"seq"`
	Platform string    `json:"platform"`
	Author   string    `json:"author"`
	Text     string    `json:"text"`
	Time     time.Time `json:"time"`
	// Simulated marks test messages, which must never pass for real ones.
	Simulated bool `json:"simulated,omitempty"`
}

// Limits of what a source may send.
const (
	maxAuthor    = 64
	maxText      = 500
	maxPerSecond = 50
)

// Errors of Publish.
var (
	ErrDisabled = errors.New("the chat is turned off")
	ErrMessage  = errors.New("a message needs a known platform, an author and text")
	ErrTooFast  = errors.New("too many chat messages at once")
)

// Hub keeps the newest messages of every source. It is safe for concurrent use
// and never blocks a publisher.
type Hub struct {
	platforms []string

	mu       sync.Mutex
	enabled  bool
	history  int
	messages []Message
	seq      uint64
	second   int64
	count    int
	sources  map[string]time.Time // last message per platform
}

// New returns a disabled hub for the given platforms.
func New(platforms []string) *Hub {
	return &Hub{platforms: platforms, history: 200, sources: map[string]time.Time{}}
}

// Configure turns the chat on or off and bounds its history. Turning it off
// forgets every message.
func (h *Hub) Configure(enabled bool, history int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.enabled, h.history = enabled, max(history, 1)
	if !enabled {
		h.messages = nil
		h.sources = map[string]time.Time{}
	}
	h.trim()
}

func (h *Hub) trim() {
	if extra := len(h.messages) - h.history; extra > 0 {
		h.messages = slices.Delete(h.messages, 0, extra)
	}
}

// clean drops control and formatting characters, including the ones that reorder
// text, and cuts to n runes.
func clean(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case unicode.IsControl(r), r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			return -1
		}
		return r
	}, s)
	r := []rune(strings.TrimSpace(s))
	return string(r[:min(len(r), n)])
}

// Publish adds a message from a source.
func (h *Hub) Publish(m Message, now time.Time) error {
	m.Author, m.Text = clean(m.Author, maxAuthor), clean(m.Text, maxText)
	if !slices.Contains(h.platforms, m.Platform) || m.Author == "" || m.Text == "" {
		return ErrMessage
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.enabled {
		return ErrDisabled
	}
	if s := now.Unix(); s != h.second {
		h.second, h.count = s, 0
	}
	if h.count++; h.count > maxPerSecond {
		return ErrTooFast
	}
	h.seq++
	m.Seq, m.Time = h.seq, now.UTC()
	h.messages = append(h.messages, m)
	h.sources[m.Platform] = now
	h.trim()
	return nil
}

// Feed is what a reader gets.
type Feed struct {
	Enabled  bool      `json:"enabled"`
	Messages []Message `json:"messages"`
	Latest   uint64    `json:"latest"`
	// Cleared is the newest sequence number removed by Clear: a reader drops what
	// it shows up to there.
	Cleared uint64 `json:"cleared"`
	// Sources says when each platform last sent a message.
	Sources map[string]time.Time `json:"sources"`
}

// Since returns the messages after the sequence number.
func (h *Hub) Since(after uint64) Feed {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := Feed{Enabled: h.enabled, Messages: []Message{}, Latest: h.seq, Cleared: h.seq, Sources: map[string]time.Time{}}
	if len(h.messages) > 0 {
		f.Cleared = h.messages[0].Seq - 1
	}
	for _, m := range h.messages {
		if m.Seq > after {
			f.Messages = append(f.Messages, m)
		}
	}
	for k, v := range h.sources {
		f.Sources[k] = v
	}
	return f
}

// Clear forgets every message.
func (h *Hub) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.messages = nil
}

// samples are the lines the simulator sends.
var samples = []struct{ platform, author, text string }{
	{"youtube", "Test viewer", "This is a simulated message."},
	{"twitch", "test_user", "Simulated chat: hello!"},
	{"kick", "tester", "Another simulated message with <b>markup</b> that stays text."},
	{"facebook", "Sample Person", "Simulated comment."},
}

// Simulate publishes one marked test message per platform.
func (h *Hub) Simulate(now time.Time) error {
	for _, s := range samples {
		if err := h.Publish(Message{Platform: s.platform, Author: s.author, Text: s.text, Simulated: true}, now); err != nil {
			return err
		}
	}
	return nil
}
