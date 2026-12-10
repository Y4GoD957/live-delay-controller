package hotkeys

import (
	"context"
	"testing"
	"time"
)

// Uses a combination no one is likely to own. The key press is simulated by
// posting the message Windows would post, so no input reaches other programs.
func TestRegisterDispatchConflictAndRelease(t *testing.T) {
	combo, err := Parse("Ctrl+Alt+Shift+Win+F24")
	if err != nil {
		t.Fatal(err)
	}
	pressed := make(chan struct{}, 1)
	bindings := []Binding{{Combo: combo, Label: "test", Action: func() { pressed <- struct{}{} }}}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first, conflicts := Listen(ctx, bindings)
	if len(conflicts) != 0 {
		t.Skipf("cannot register hotkeys in this session: %v", conflicts)
	}

	postThreadMessage.Call(uintptr(first.thread), wmHotkey, 1, 0)
	select {
	case <-pressed:
	case <-time.After(2 * time.Second):
		t.Fatal("hotkey was not dispatched")
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	second, conflicts := Listen(ctx2, bindings)
	if len(conflicts) != 1 {
		t.Errorf("conflict not detected: %v", conflicts)
	}
	cancel2()
	second.Wait()

	cancel()
	first.Wait()

	ctx3, cancel3 := context.WithCancel(context.Background())
	third, conflicts := Listen(ctx3, bindings)
	if len(conflicts) != 0 {
		t.Errorf("hotkey not released: %v", conflicts)
	}
	cancel3()
	third.Wait()
}
