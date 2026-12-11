package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoverDamagedSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	c := Default()
	c.DefaultDelaySeconds = 45
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	c.DefaultDelaySeconds = 90
	if err := Save(path, c); err != nil { // the backup now holds 45
		t.Fatal(err)
	}
	for _, damage := range []string{`{"defaultDelaySeconds": `, `{"apiAddress": "0.0.0.0:1"}`} {
		if err := os.WriteFile(path, []byte(damage), 0o600); err != nil {
			t.Fatal(err)
		}
		got, notice, err := Recover(path)
		if err != nil || got.DefaultDelaySeconds != 45 || !strings.Contains(notice, "last good copy") {
			t.Fatalf("%q: %d %q %v", damage, got.DefaultDelaySeconds, notice, err)
		}
		if _, notice, err := Recover(path); err != nil || notice != "" {
			t.Fatalf("recovered file: %q %v", notice, err)
		}
	}
	kept, _ := filepath.Glob(path + ".damaged-*")
	if len(kept) == 0 {
		t.Error("the damaged file was not kept")
	}
}

func TestRecoverWithoutBackupUsesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, notice, err := Recover(path)
	if err != nil || got.DefaultDelaySeconds != Default().DefaultDelaySeconds || !strings.Contains(notice, "defaults") {
		t.Fatalf("%q %v", notice, err)
	}
}

func TestNewerSettingsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	original := []byte(`{"schemaVersion": 9, "somethingNew": true}`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, notice, err := Recover(path); err != nil || notice == "" {
		t.Fatal(notice, err)
	}
	if kept, err := os.ReadFile(path + ".schema9"); err != nil || string(kept) != string(original) {
		t.Errorf("%q %v", kept, err)
	}
}
