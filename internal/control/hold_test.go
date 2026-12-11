package control

import (
	"errors"
	"testing"
)

func TestHoldingOutputsKeepsTheBroadcastOff(t *testing.T) {
	c, _, _ := newController(t)

	if err := c.HoldOutputs(true); err != nil {
		t.Fatal(err)
	}
	if !c.Status().OutputsHeld {
		t.Error("status does not report the hold")
	}
	if err := c.HoldOutputs(false); err != nil {
		t.Fatal(err)
	}
	if c.Status().OutputsHeld {
		t.Error("the hold was not released")
	}

	// an open broadcast is never held: that would not stop it, only mislead
	c.StartOutputs()
	defer c.StopOutputs()
	if err := c.HoldOutputs(true); !errors.Is(err, ErrInvalid) {
		t.Errorf("holding a running broadcast: %v", err)
	}
}
