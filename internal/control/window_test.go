package control

import (
	"errors"
	"testing"
	"time"
)

func TestWindowCommandIsDeliveredAndAcknowledged(t *testing.T) {
	var w windowChannel
	result := make(chan error, 1)
	go func() { result <- w.send(WindowCommand{Action: "navigate", Page: "settings"}, 2*time.Second) }()

	var cmd *WindowCommand
	for i := 0; i < 200 && cmd == nil; i++ {
		time.Sleep(5 * time.Millisecond)
		cmd = w.current()
	}
	if cmd == nil || cmd.Page != "settings" {
		t.Fatalf("command not offered: %+v", cmd)
	}
	w.ack(cmd.ID)
	w.ack(cmd.ID) // a duplicate acknowledgment is harmless
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if w.current() != nil {
		t.Error("acknowledged command still offered")
	}
}

func TestWindowCommandWithoutAWindowFails(t *testing.T) {
	var w windowChannel
	err := w.send(WindowCommand{Action: "compact", Mode: "toggle"}, 50*time.Millisecond)
	if !errors.Is(err, ErrNoWindow) {
		t.Fatalf("got %v, want ErrNoWindow", err)
	}
	if w.current() != nil {
		t.Error("an expired command is still offered")
	}
	w.ack(1) // late acknowledgment of an expired command
}

func TestWindowCommandValidation(t *testing.T) {
	var w windowChannel
	for _, cmd := range []WindowCommand{
		{Action: "format"}, {Action: "navigate", Page: "../x"}, {Action: "navigate"},
		{Action: "onTop", Mode: "maybe"}, {Action: "compact"},
	} {
		if err := w.send(cmd, time.Millisecond); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: got %v, want ErrInvalid", cmd, err)
		}
	}
}
