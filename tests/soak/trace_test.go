package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The trace measures the age of media by finding the same audio packet again,
// and dates the worst deviation.
func TestTraceAgeAndPeaks(t *testing.T) {
	dir := t.TempDir()
	tr, err := newTrace(dir, time.Now(), time.Minute, []string{"healthy1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := tr.header(); err != nil {
		t.Fatal(err)
	}
	tr.packet(ingestName, false, 0, 0, 0, []byte("frame"))
	time.Sleep(50 * time.Millisecond)
	tr.packet("healthy1", false, 0, 0, 0, []byte("frame"))
	tr.packet("healthy1", false, 0, 0, 0, []byte("screen"))
	tr.packet("healthy1", true, time.Second, -1500*time.Millisecond, 0, nil)
	tr.packet("healthy1", true, 2*time.Second, 20*time.Millisecond, 0, nil)
	tr.row(traced{})
	protected := traced{Protection: "protected", Requested: 0.04}
	for range 2 {
		tr.packet("healthy1", false, 0, 0, 0, []byte("frame"))
		tr.row(protected)
	}
	tr.close()

	s := tr.summary()
	h := s.Streams["healthy1"]
	if h.Behind.MS != 1500 || h.Behind.DTSMS != 1000 || h.Behind.Wall == "" || h.Ahead.MS != 20 || s.Dumps != 1 {
		t.Errorf("peaks %+v %+v, %d dumps", h.Behind, h.Ahead, s.Dumps)
	}
	rows, err := os.ReadFile(filepath.Join(dir, "timeline.csv"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(rows)), "\n")
	header, row := strings.Split(lines[0], ","), strings.Split(lines[1], ",")
	cell := func(name string) string {
		for i, h := range header {
			if h == name {
				return row[i]
			}
		}
		t.Fatalf("no column %s", name)
		return ""
	}
	if age, err := time.ParseDuration(cell("healthy1.ageMinMS") + "ms"); err != nil || age < 50*time.Millisecond {
		t.Errorf("media age %q", cell("healthy1.ageMinMS"))
	}
	// the row where protection began is not measured
	if h.MarginedSeconds != 1 || h.Margin < 10 {
		t.Errorf("protected margin %d ms over %d s", h.Margin, h.MarginedSeconds)
	}
	if cell("healthy1.unmatched") != "1" || cell("healthy1.driftMinMS") != "-1500" {
		t.Errorf("row %v", row)
	}
	dump, err := os.ReadFile(filepath.Join(dir, "deviation-01-healthy1.csv"))
	if err != nil || !strings.Contains(string(dump), "healthy1,video,1000,-1500,") {
		t.Errorf("dump %q, %v", dump, err)
	}
}
