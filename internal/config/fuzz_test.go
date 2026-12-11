package config

import (
	"os"
	"path/filepath"
	"testing"
)

// Whatever is in the settings file, the application starts with usable settings.
func FuzzRecover(f *testing.F) {
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"presets": null, "hotkeys": [{}], "platforms": [{"id": ""}]}`))
	f.Add([]byte(`{"schemaVersion": 5}`))
	f.Add([]byte("\xef\xbb\xbf{}"))
	f.Fuzz(func(t *testing.T, data []byte) {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		c, _, err := Recover(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
	})
}
