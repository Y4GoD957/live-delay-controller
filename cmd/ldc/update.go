package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/update"
)

// Checks made without being asked, for who turned them on.
const (
	firstCheck = 30 * time.Second
	checkEvery = 24 * time.Hour
)

// installedCopy reports whether this executable was put here by the installer,
// which leaves its uninstaller next to it.
func installedCopy() bool {
	exe, err := os.Executable()
	if err != nil || runtime.GOOS != "windows" {
		return false
	}
	_, err = os.Stat(filepath.Join(filepath.Dir(exe), "unins000.exe"))
	return err == nil
}

// newUpdater keeps downloads in dir. quit is nil when the application cannot
// close itself, and then it does not install either.
func newUpdater(dir string, c *control.Controller, quit func(), log *slog.Logger) *update.Updater {
	return update.New(update.Options{
		Current:     version,
		Dir:         dir,
		Installable: installedCopy() && quit != nil,
		Busy:        c.CuttingNow,
		Launch: func(path string) error {
			// the installer waits for this process to close before replacing it
			cmd := exec.Command(path, "/AFTEREXIT=yes")
			if err := cmd.Start(); err != nil {
				return fmt.Errorf("start the installer: %w", err)
			}
			return cmd.Process.Release()
		},
		Quit: quit,
		Log:  log,
	})
}

// checkUpdates looks once a day while automatic checks are on and says once per
// version that there is a new one. It never downloads or installs by itself.
func checkUpdates(ctx context.Context, u *update.Updater, c *control.Controller, t *tray) {
	announced := ""
	timer := time.NewTimer(firstCheck)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		timer.Reset(checkEvery)
		settings := c.Settings()
		if !settings.Updates.Automatic {
			continue
		}
		// a failure is logged by the updater and shown on the About page
		_ = u.Check(ctx, settings.Updates.Channel)
		if s := u.State(); s.Status == update.Available && s.Latest.Version != announced && t != nil && settings.Interface.Notifications {
			announced = s.Latest.Version
			t.icon.Notify(appName, t.text("update"))
		}
	}
}
