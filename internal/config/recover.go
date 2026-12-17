package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

// SchemaVersion is the format of the settings file this program writes. Files
// without one are from before it was recorded and need no change.
const SchemaVersion = 1

// Recover is Load for the application's start: a damaged file must not keep it
// from opening. notice is empty, or says what was done, so it can be shown.
// The damaged or newer file is always kept.
func Recover(path string) (c Config, notice string, err error) {
	c, err = Load(path)
	if err == nil {
		if c.SchemaVersion <= SchemaVersion {
			return c, "", nil
		}
		kept := fmt.Sprintf("%s.schema%d", path, c.SchemaVersion)
		if err := copyFile(path, kept); err != nil {
			return Config{}, "", fmt.Errorf("keep the settings of a newer version: %w", err)
		}
		return c, "these settings were written by a newer version; a copy was kept as " + kept, nil
	}
	var damaged *DamagedError
	if !errors.As(err, &damaged) {
		return Config{}, "", err // unreadable is not the same as damaged
	}

	kept := path + ".damaged-" + time.Now().Format("20060102-150405")
	if renameErr := os.Rename(path, kept); renameErr != nil {
		return Config{}, "", errors.Join(err, renameErr)
	}
	c, from := Default(), "the defaults"
	// asked first: Load creates a file that is missing
	if _, statErr := os.Stat(backupPath(path)); statErr == nil {
		if backup, backupErr := Load(backupPath(path)); backupErr == nil {
			c, from = backup, "the last good copy"
		}
	}
	if err := Save(path, c); err != nil {
		return Config{}, "", err
	}
	return c, fmt.Sprintf("the settings file was damaged: restored %s and kept the damaged file as %s", from, kept), nil
}

// DamagedError is a settings file that can be read but not used.
type DamagedError struct{ err error }

func (e *DamagedError) Error() string { return e.err.Error() }

// Unwrap returns what is wrong with the file.
func (e *DamagedError) Unwrap() error { return e.err }

// backupPath holds the settings as they were before the last change.
func backupPath(path string) string { return path + ".bak" }

// keepBackup copies the current file aside if it is a usable one, so a damaged
// file never replaces a good copy.
func keepBackup(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	c := Default()
	if json.Unmarshal(withoutBOM(data), &c) != nil || c.Validate() != nil {
		return nil
	}
	return os.WriteFile(backupPath(path), data, 0o600)
}

// Keep saves a copy of the settings file under a suffix, before a change that
// replaces much of it.
func Keep(path, suffix string) error { return copyFile(path, path+suffix) }

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o600)
}
