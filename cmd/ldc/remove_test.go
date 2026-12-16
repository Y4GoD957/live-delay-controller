package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Y4GoD957/live-delay-controller/internal/api"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

// installation writes what a used installation leaves in its directory.
func installation(t *testing.T) (configPath string, store *secrets.Memory) {
	t.Helper()
	dir := t.TempDir()
	configPath = filepath.Join(dir, "config.json")
	cfg := config.Default()
	cfg.Platforms = []config.Platform{{ID: "kept", Name: "Kept", URL: "rtmp://127.0.0.1:1/live"}}
	cfg.Normalize()
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config.json.bak", "api-token", "window.json", "integrations.json.tmp", "integrations.json.damaged", "logs/ldc.log", "webview2/state", "updates/setup.exe"} {
		write(t, filepath.Join(dir, name))
	}
	if _, _, err := api.LoadGrants(filepath.Join(dir, "integrations.json")).Issue("Deck", "streamdeck", []string{api.ScopeDelay}); err != nil {
		t.Fatal(err)
	}
	store = &secrets.Memory{}
	for _, id := range []string{"kept", "obs-websocket"} {
		if err := store.Set(id, "secret"); err != nil {
			t.Fatal(err)
		}
	}
	return configPath, store
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	// valid enough for no reader to matter: these are only deleted
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func left(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestRemovalLeavesNothingOfTheApplication(t *testing.T) {
	configPath, store := installation(t)
	if err := removeAll(configPath, store); err != nil {
		t.Fatal(err)
	}
	if names := left(t, filepath.Dir(configPath)); len(names) > 0 {
		t.Errorf("left behind: %v", names)
	}
	if ids, _ := store.List(); len(ids) > 0 {
		t.Errorf("secrets left behind: %v", ids)
	}
	if got := api.LoadGrants(filepath.Join(filepath.Dir(configPath), grantsName)).List(); len(got) > 0 {
		t.Errorf("integrations still authorized: %v", got)
	}
}

func TestRemovalKeepsUnrelatedFilesAndSecrets(t *testing.T) {
	configPath, store := installation(t)
	dir := filepath.Dir(configPath)
	write(t, filepath.Join(dir, "my-notes.txt"))
	write(t, filepath.Join(dir, "other.json"))
	// a directory that is not the installed one does not own every entry
	if err := store.Set("someone-else", "secret"); err != nil {
		t.Fatal(err)
	}
	if err := removeAll(configPath, store); err != nil {
		t.Fatal(err)
	}
	if names := left(t, dir); len(names) != 2 {
		t.Errorf("want only the two unrelated files, found %v", names)
	}
	if _, err := store.Get("someone-else"); err != nil {
		t.Errorf("unrelated secret: %v", err)
	}
}

// An earlier removal may have left only the credentials.
func TestRemovalWorksWithoutASettingsFile(t *testing.T) {
	configPath, store := installation(t)
	for _, name := range []string{configPath, configPath + ".bak"} {
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	if err := removeAll(configPath, store); err != nil {
		t.Fatal(err)
	}
	if names := left(t, filepath.Dir(configPath)); len(names) > 0 {
		t.Errorf("left behind: %v", names)
	}
}

type refusingStore struct{ *secrets.Memory }

func (refusingStore) Delete(string) error { return errors.New("access denied") }

func TestRemovalReportsWhatItCouldNotDelete(t *testing.T) {
	configPath, store := installation(t)
	if err := removeAll(configPath, refusingStore{store}); err == nil {
		t.Fatal("a removal that left secrets reported success")
	}
	// the rest is removed all the same
	if names := left(t, filepath.Dir(configPath)); len(names) > 0 {
		t.Errorf("left behind: %v", names)
	}
}

func TestFirstStartDiscardsCredentialsLeftByARemoval(t *testing.T) {
	configPath, _ := installation(t)
	grants := filepath.Join(filepath.Dir(configPath), grantsName)

	// an upgrade or a normal start keeps them
	if discarded, err := discardOrphanAuthorization(configPath); discarded || err != nil {
		t.Fatal(discarded, err)
	}
	// so does a start that can still recover the settings from a copy
	if err := os.Rename(configPath, configPath+".damaged-1"); err != nil {
		t.Fatal(err)
	}
	if discarded, err := discardOrphanAuthorization(configPath); discarded || err != nil {
		t.Fatal(discarded, err)
	}
	if len(api.LoadGrants(grants).List()) != 1 {
		t.Fatal("credentials of a configured installation were discarded")
	}

	copies, err := filepath.Glob(configPath + ".*")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range copies {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	if discarded, err := discardOrphanAuthorization(configPath); !discarded || err != nil {
		t.Fatal(discarded, err)
	}
	if got := api.LoadGrants(grants).List(); len(got) > 0 {
		t.Fatalf("orphan credentials survived: %v", got)
	}
}
