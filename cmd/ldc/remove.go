package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

// removeData deletes what the application stored for this user.
func removeData(configPath string) error {
	release, first, err := desktop.Instance(configPath)
	if err != nil {
		return err
	}
	if !first {
		return errors.New("close the application before removing its data")
	}
	defer release()

	if _, err := os.Stat(configPath); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	store, err := secrets.System()
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range control.SecretIDs(cfg) {
		if err := store.Delete(id); err != nil && !errors.Is(err, secrets.ErrNotFound) {
			errs = append(errs, fmt.Errorf("remove stored secret %s: %w", id, err))
		}
	}

	// only what the application created: the directory may hold other files
	dir := filepath.Dir(configPath)
	for _, name := range []string{filepath.Base(configPath), "api-token", "logs", "webview2"} {
		errs = append(errs, os.RemoveAll(filepath.Join(dir, name)))
	}
	_ = os.Remove(dir) // succeeds only if now empty
	return errors.Join(errs...)
}
