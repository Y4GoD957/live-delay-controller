package main

import (
	"slices"
	"testing"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

func state(delay, protection string) control.Snapshot {
	return control.Snapshot{Delay: control.DelayStatus{State: delay, Protection: protection, RequestedSeconds: 30}}
}

func keys(notices []notice) []string {
	var out []string
	for _, n := range notices {
		out = append(out, n.key)
	}
	return out
}

func TestNoticesFollowSettledStatesOnly(t *testing.T) {
	var w watcher
	for i, step := range []struct {
		s    control.Snapshot
		want []string
	}{
		{state("idle", "disabled"), nil},
		{state("live", "disabled"), nil},
		{state("buffering", "disabled"), nil},
		{state("delayed", "disabled"), []string{"delayed"}},
		{state("transition", "disabled"), nil},
		{state("delayed", "disabled"), nil}, // another value of delay
		{state("buffering", "arming"), nil},
		{state("delayed", "protected"), []string{"protected"}},
		{state("buffering", "transitioning"), nil},
		{state("delayed", "protected"), nil},
		{state("error", "error"), []string{"delay-error"}},
		{state("error", "error"), nil},
		{state("live", "disabled"), []string{"live"}},
	} {
		if got := keys(w.update(step.s)); !slices.Equal(got, step.want) {
			t.Errorf("step %d: %v, want %v", i, got, step.want)
		}
	}
}

func TestNoticesAboutConnections(t *testing.T) {
	snapshot := func(publishing, running bool, link string) control.Snapshot {
		s := state("live", "disabled")
		s.Publishing, s.OutputsRunning, s.OBSConnected = publishing, running, publishing
		s.Links = []control.Link{{ID: "a", Name: "A", State: link}}
		return s
	}
	var w watcher
	for i, step := range []struct {
		s    control.Snapshot
		want []string
	}{
		{snapshot(true, true, "connecting"), nil},
		{snapshot(true, true, "connected"), nil}, // first connection is expected
		{snapshot(true, true, "retrying"), []string{"down:a"}},
		{snapshot(true, true, "connecting"), nil},
		{snapshot(true, true, "retrying"), nil},
		{snapshot(true, true, "connected"), []string{"up:a"}},
		{snapshot(true, false, "stopped"), nil}, // stopped by the user
		{snapshot(true, true, "connected"), nil},
		{snapshot(false, true, "connected"), []string{"ingest", "websocket"}},
	} {
		if got := keys(w.update(step.s)); !slices.Equal(got, step.want) {
			t.Errorf("step %d: %v, want %v", i, got, step.want)
		}
	}
}

// every notice must have its texts in both languages
func TestNoticeTextsExist(t *testing.T) {
	for _, key := range []string{
		"problem", "protectedTitle", "protectedBody", "delayTitle", "delayBody", "liveTitle", "liveBody",
		"obsTitle", "ingestLost", "websocketLost", "destinationTitle", "destinationBack", "destinationLost",
	} {
		if text := trayText[key]; text[0] == "" || text[1] == "" {
			t.Errorf("missing text %q", key)
		}
	}
}
