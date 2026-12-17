package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

// Integration credentials live apart from the settings. The other two names are
// what an interrupted save and a damaged file leave behind.
const grantsName = "integrations.json"

var grantFiles = []string{grantsName, grantsName + ".tmp", grantsName + ".damaged"}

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

	store, err := secrets.System()
	if err != nil {
		// authorization must not survive a problem with the credential store
		return errors.Join(err, revokeAuthorization(filepath.Dir(configPath)))
	}
	return removeAll(configPath, store)
}

// removeAll removes the files and stored secrets. It goes on after a failure and
// reports every one, so nothing left behind passes for a complete removal.
func removeAll(configPath string, store secrets.Store) error {
	dir := filepath.Dir(configPath)
	// first what grants access to the application: whatever fails later, earlier
	// integration tokens are dead
	errs := []error{revokeAuthorization(dir)}

	// copies kept by recovery and import may name destinations of their own
	copies, err := filepath.Glob(configPath + ".*")
	if err != nil {
		errs = append(errs, err)
	}
	ids := control.SecretIDs(config.Config{})
	for _, file := range append([]string{configPath}, copies...) {
		// reading a missing file would create it
		if _, err := os.Stat(file); err != nil {
			continue
		}
		cfg, err := config.Load(file)
		if err != nil {
			continue // damaged: the file is deleted below all the same
		}
		ids = append(ids, control.SecretIDs(cfg)...)
	}
	// the installed application also owns every entry under its own name, such
	// as the key of a destination that only a damaged file still mentions
	if lister, ok := store.(secrets.Lister); ok && isDefaultConfig(configPath) {
		stored, err := lister.List()
		errs = append(errs, err)
		ids = append(ids, stored...)
	}
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if err := store.Delete(id); err != nil && !errors.Is(err, secrets.ErrNotFound) {
			errs = append(errs, fmt.Errorf("remove stored secret %s: %w", id, err))
		}
	}

	// only what the application created: the directory may hold other files
	for _, file := range copies {
		errs = append(errs, os.Remove(file))
	}
	for _, name := range []string{filepath.Base(configPath), "api-token", "window.json", "chatwindow.json", "logs", "webview2", "updates"} {
		errs = append(errs, os.RemoveAll(filepath.Join(dir, name)))
	}
	_ = os.Remove(dir) // succeeds only if now empty
	return errors.Join(errs...)
}

// revokeAuthorization deletes the integration credentials. A file that cannot be
// deleted is emptied instead, so the tokens stop working either way, and the
// failure is still reported.
func revokeAuthorization(dir string) error {
	var errs []error
	for _, name := range grantFiles {
		path := filepath.Join(dir, name)
		err := os.Remove(path)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if name == grantsName {
			err = errors.Join(err, os.Truncate(path, 0))
		}
		errs = append(errs, fmt.Errorf("remove integration credentials: %w", err))
	}
	return errors.Join(errs...)
}

// discardOrphanAuthorization runs before a first start. Credentials found
// without any settings file are what an earlier removal left behind, and must
// not come back to life with the new installation.
func discardOrphanAuthorization(configPath string) (discarded bool, err error) {
	copies, err := filepath.Glob(configPath + ".*")
	if err != nil {
		return false, err
	}
	for _, file := range append([]string{configPath}, copies...) {
		if _, err := os.Stat(file); err == nil {
			return false, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, nil // unknown: keep what is there
		}
	}
	dir := filepath.Dir(configPath)
	if _, err := os.Stat(filepath.Join(dir, grantsName)); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return true, revokeAuthorization(dir)
}

func isDefaultConfig(path string) bool {
	dir, err := config.DefaultDir()
	return err == nil && strings.EqualFold(filepath.Clean(path), filepath.Join(dir, "config.json"))
}
