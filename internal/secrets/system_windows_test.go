package secrets

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// Uses the real Credential Manager with a unique, temporary, fake secret.
func TestWindowsCredentialManagerRoundTrip(t *testing.T) {
	s, err := System()
	if err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprintf("test-%d-%d", os.Getpid(), time.Now().UnixNano())
	t.Cleanup(func() { _ = s.Delete(id) })

	if _, err := s.Get(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get before Set: %v", err)
	}
	if err := s.Set(id, "fake-key-value"); err != nil {
		t.Skipf("credential store unavailable: %v", err) // e.g. service accounts
	}
	if got, err := s.Get(id); err != nil || got != "fake-key-value" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if err := s.Delete(id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete: %v", err)
	}
	if err := s.Delete(id); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
}
