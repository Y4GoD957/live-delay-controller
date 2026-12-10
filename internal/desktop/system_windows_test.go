package desktop

import "testing"

func TestAutostartRoundTrip(t *testing.T) {
	// a throwaway value name, removed at the end
	a := Autostart{Name: "LiveDelayController-test", Args: []string{"-minimized"}}
	t.Cleanup(func() {
		if err := a.Set(false); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []bool{true, false} {
		if err := a.Set(want); err != nil {
			t.Fatal(err)
		}
		got, err := a.Enabled()
		if err != nil || got != want {
			t.Fatalf("enabled = %v, %v; want %v", got, err, want)
		}
	}
}

func TestSecondInstanceIsDetected(t *testing.T) {
	release, first, err := Instance("desktop-test")
	if err != nil || !first {
		t.Fatalf("first = %v, %v", first, err)
	}
	if _, second, err := Instance("desktop-test"); err != nil || second {
		t.Fatalf("second claim succeeded: %v %v", second, err)
	}
	release()
	release2, again, err := Instance("desktop-test")
	if err != nil || !again {
		t.Fatalf("after release: %v %v", again, err)
	}
	release2()
}
