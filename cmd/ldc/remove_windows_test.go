package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Y4GoD957/live-delay-controller/internal/api"
)

// A file another program holds open cannot be deleted on Windows. The
// credentials in it must stop working anyway, and the removal must say so.
func TestRemovalOfAHeldCredentialFileRevokesAndReports(t *testing.T) {
	configPath, store := installation(t)
	grants := filepath.Join(filepath.Dir(configPath), grantsName)
	held, err := os.Open(grants)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	if err := removeAll(configPath, store); err == nil {
		t.Fatal("a removal that left a file reported success")
	}
	if got := api.LoadGrants(grants).List(); len(got) > 0 {
		t.Fatalf("integrations still authorized: %v", got)
	}
}
