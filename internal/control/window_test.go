package control

import (
	"errors"
	"sync"
	"testing"
	"time"
)

var settings = WindowCommand{Action: "navigate", Page: "settings"}

// offered waits until the channel has a command for the window and takes it.
func offered(t *testing.T, w *windowChannel) *WindowCommand {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cmd := w.take(); cmd != nil {
			return cmd
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("no command was offered")
	return nil
}

func sendAsync(w *windowChannel, cmd WindowCommand, timeout time.Duration) <-chan error {
	result := make(chan error, 1)
	go func() { result <- w.send(cmd, timeout) }()
	return result
}

func TestWindowCommandIsDeliveredAndAcknowledged(t *testing.T) {
	var w windowChannel
	result := sendAsync(&w, settings, 5*time.Second)
	cmd := offered(t, &w)
	if cmd.Page != "settings" {
		t.Fatalf("wrong command: %+v", cmd)
	}
	if w.take() != nil {
		t.Error("a command was handed out twice")
	}
	w.ack(cmd.ID)
	w.ack(cmd.ID) // a duplicate acknowledgment is harmless
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func TestWindowCommandWithoutAWindowNeverRuns(t *testing.T) {
	var w windowChannel
	err := w.send(WindowCommand{Action: "compact", Mode: "toggle"}, 20*time.Millisecond)
	if !errors.Is(err, ErrNoWindow) {
		t.Fatalf("got %v, want ErrNoWindow", err)
	}
	// a window that appears afterwards is not handed the expired command
	if w.take() != nil {
		t.Error("an expired command that never started was offered later")
	}
	w.ack(1) // a late acknowledgment of it changes nothing
}

// waitActive blocks until a command is waiting for the window.
func waitActive(t *testing.T, w *windowChannel) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		w.mu.Lock()
		have := w.active != nil
		w.mu.Unlock()
		if have {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("no command was waiting")
}

// A second command waits for the first instead of replacing it.
func TestWindowCommandsAreQueuedNotOverwritten(t *testing.T) {
	var w windowChannel
	first := sendAsync(&w, settings, 5*time.Second)
	waitActive(t, &w)
	second := sendAsync(&w, WindowCommand{Action: "navigate", Page: "logs"}, 5*time.Second)

	cmd := offered(t, &w)
	if cmd.Page != "settings" {
		t.Fatalf("the first command was replaced by %q", cmd.Page)
	}
	w.ack(cmd.ID)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	cmd = offered(t, &w)
	if cmd.Page != "logs" {
		t.Fatalf("the second command was %q", cmd.Page)
	}
	w.ack(cmd.ID)
	if err := <-second; err != nil {
		t.Fatal(err)
	}
}

// A command that waited so long behind another that its time ran out never runs.
func TestWindowCommandExpiresBehindAnother(t *testing.T) {
	var w windowChannel
	first := sendAsync(&w, settings, 5*time.Second)
	offeredFirst := offered(t, &w)
	err := w.send(WindowCommand{Action: "navigate", Page: "logs"}, 30*time.Millisecond)
	if !errors.Is(err, ErrNoWindow) {
		t.Fatalf("got %v, want ErrNoWindow", err)
	}
	w.ack(offeredFirst.ID)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if w.take() != nil {
		t.Error("the expired command ran after the first one ended")
	}
}

// Taken but never confirmed: the result is uncertain, and the command is not
// handed out again to a window that restarts.
func TestWindowCommandTakenButUnconfirmedIsUncertain(t *testing.T) {
	var w windowChannel
	result := sendAsync(&w, settings, 100*time.Millisecond)
	cmd := offered(t, &w)
	if err := <-result; !errors.Is(err, ErrWindowUnconfirmed) {
		t.Fatalf("got %v, want ErrWindowUnconfirmed", err)
	}
	w.ack(cmd.ID) // the window answers too late
	if w.take() != nil {
		t.Error("a window that restarted was handed the command again")
	}
	// the channel works for the next command
	next := sendAsync(&w, WindowCommand{Action: "navigate", Page: "logs"}, 5*time.Second)
	again := offered(t, &w)
	w.ack(again.ID)
	if err := <-next; err != nil {
		t.Fatal(err)
	}
}

// An acknowledgment for a command that was never handed out must not complete it.
func TestWindowAcknowledgmentOfAnUntakenCommandIsIgnored(t *testing.T) {
	var w windowChannel
	result := sendAsync(&w, settings, 50*time.Millisecond)
	waitActive(t, &w)
	w.ack(1)
	if err := <-result; !errors.Is(err, ErrNoWindow) {
		t.Fatalf("got %v, want ErrNoWindow", err)
	}
}

func TestWindowChannelShutdown(t *testing.T) {
	var w windowChannel
	taken := sendAsync(&w, settings, 5*time.Second)
	offered(t, &w)
	queued := sendAsync(&w, WindowCommand{Action: "navigate", Page: "logs"}, 5*time.Second)
	w.close()
	if err := <-taken; !errors.Is(err, ErrWindowUnconfirmed) {
		t.Errorf("taken command: got %v, want ErrWindowUnconfirmed", err)
	}
	if err := <-queued; !errors.Is(err, ErrShuttingDown) {
		t.Errorf("queued command: got %v, want ErrShuttingDown", err)
	}
	if err := w.send(settings, time.Second); !errors.Is(err, ErrShuttingDown) {
		t.Errorf("after closing: got %v, want ErrShuttingDown", err)
	}
	w.close() // closing twice is harmless
}

// Many senders at once: every command that is acknowledged ran exactly once.
func TestWindowCommandsFromManySendersRunOnce(t *testing.T) {
	var w windowChannel
	const n = 20
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = w.send(WindowCommand{Action: "navigate", Page: "logs"}, 10*time.Second)
		}()
	}
	seen := map[uint64]bool{}
	for range n {
		cmd := offered(t, &w)
		if seen[cmd.ID] {
			t.Fatalf("command %d was handed out twice", cmd.ID)
		}
		seen[cmd.ID] = true
		w.ack(cmd.ID)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("sender %d: %v", i, err)
		}
	}
}

func TestWindowCommandValidation(t *testing.T) {
	var w windowChannel
	for _, cmd := range []WindowCommand{
		{Action: "format-disk"},
		{Action: "navigate", Page: "../secrets"},
		{Action: "compact", Mode: "sideways"},
		{Action: "onTop"},
	} {
		if err := w.send(cmd, time.Second); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: got %v, want ErrInvalid", cmd, err)
		}
	}
}
