package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRectStaysOnTheScreen(t *testing.T) {
	area := Rect{Width: 1920, Height: 1040}
	for _, c := range []struct{ in, want Rect }{
		{Rect{X: 100, Y: 100, Width: 800, Height: 600}, Rect{X: 100, Y: 100, Width: 800, Height: 600}},
		{Rect{X: 4000, Y: -50, Width: 400, Height: 500}, Rect{X: 1520, Y: 0, Width: 400, Height: 500}},
		{Rect{X: -10, Y: 20, Width: 3000, Height: 2000}, Rect{X: 0, Y: 0, Width: 1920, Height: 1040}},
	} {
		if got := c.in.fit(area); got != c.want {
			t.Errorf("fit(%+v) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestWindowStateSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	if got := LoadWindowState(path); got != (WindowState{}) {
		t.Errorf("missing file: %+v", got)
	}
	want := WindowState{Compact: true, OnTop: true, Small: Rect{X: 5, Y: 6, Width: 380, Height: 560}}
	if err := want.save(path); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowState(path); got != want {
		t.Errorf("loaded %+v, want %+v", got, want)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowState(path); got != (WindowState{}) {
		t.Errorf("damaged file: %+v", got)
	}
}
