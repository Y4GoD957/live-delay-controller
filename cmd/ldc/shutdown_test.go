package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func newClosing(t *testing.T, limit time.Duration) (*closing, *lockedBuffer) {
	t.Helper()
	out := &lockedBuffer{}
	return &closing{
		log:    slog.New(slog.NewTextHandler(out, nil)),
		stacks: filepath.Join(t.TempDir(), "stacks.txt"),
		limit:  limit,
	}, out
}

func TestStalledClosingIsRecorded(t *testing.T) {
	c, out := newClosing(t, 20*time.Millisecond)
	c.step("outputs")
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(out.String(), "closing has stalled"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the stall was not reported: %s", out.String())
		}
	}
	if !strings.Contains(out.String(), "step=outputs") {
		t.Errorf("the step is missing: %s", out.String())
	}
	stacks, err := os.ReadFile(c.stacks)
	if err != nil || !strings.Contains(string(stacks), "TestStalledClosingIsRecorded") {
		t.Errorf("stacks: %v, %d bytes", err, len(stacks))
	}
	c.done()
}

func TestQuickClosingLeavesNoStacks(t *testing.T) {
	c, out := newClosing(t, 50*time.Millisecond)
	c.step("window")
	c.step("api")
	c.done()
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(c.stacks); !os.IsNotExist(err) {
		t.Errorf("stacks were written: %v", err)
	}
	if !strings.Contains(out.String(), "msg=stopped") {
		t.Errorf("log: %s", out.String())
	}
}

func TestClosingThatNeverStartedSaysNothing(t *testing.T) {
	c, out := newClosing(t, time.Millisecond)
	c.done()
	if out.String() != "" {
		t.Errorf("log: %s", out.String())
	}
}
