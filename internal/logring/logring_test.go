package logring

import (
	"io"
	"log/slog"
	"testing"
)

func TestKeepsTheNewestEntriesWithAttributes(t *testing.T) {
	r := New(2)
	var seen int
	r.OnEntry(func(Entry) { seen++ })
	log := slog.New(r.Handler(slog.NewTextHandler(io.Discard, nil))).With("destination", "a")

	log.Debug("filtered out")
	log.Info("one")
	log.Info("two")
	log.Warn("three", "attempt", 3)

	got := r.Entries()
	if len(got) != 2 || got[0].Message != "two" || got[1].Level != "WARN" {
		t.Fatalf("entries = %+v", got)
	}
	if got[1].Details != "destination=a attempt=3" {
		t.Errorf("details = %q", got[1].Details)
	}
	if seen != 3 {
		t.Errorf("callback ran %d times", seen)
	}
}
