package main

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/api"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
	"github.com/Y4GoD957/live-delay-controller/internal/diagnostics"
	"github.com/Y4GoD957/live-delay-controller/internal/logring"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
	"github.com/Y4GoD957/live-delay-controller/internal/sysstats"
)

const reportLines = 150

// diagnose gathers the facts for the diagnostic page and builds its report.
// Nothing leaves the computer: the user decides what to do with the text.
func diagnose(c *control.Controller, store secrets.Store, dir, token string, logs func() []logring.Entry) func() api.Diagnosis {
	return func() api.Diagnosis {
		status, settings, obsSettings := c.Status(), c.Settings(), c.OBS()
		facts := diagnostics.Facts{
			Version:             version,
			OBSFound:            desktop.FindOBS() != "",
			OBSWebSocketEnabled: status.OBS.Enabled,
			OBSConnected:        status.OBS.Connected,
			OBSVersion:          status.OBS.Version,
			OBSError:            status.OBS.LastError,
			OBSStreamDelay:      status.OBS.StreamDelay,
			OBSStreaming:        status.OBS.Streaming,
			OBSOtherOutputs:     status.OBS.OtherOutputs,
			Publishing:          status.Ingest.Publishing,
			IngestAddress:       status.Ingest.Server,
			IngestError:         status.Ingest.LastError,
			KeyframeSeconds:     status.Ingest.KeyframeSeconds,
			BufferByteLimited:   status.Buffer.ByteLimited,
			BufferMaxBytes:      uint64(settings.MaxBufferMB) << 20,
			FreeMemory:          sysstats.FreeMemory(),
			FreeDisk:            sysstats.FreeDisk(dir),
			WebView:             desktop.WebViewVersion(),
			HotkeyProblems:      c.HotkeyProblems(),
			HotkeysOff:          !c.GlobalHotkeys(),
		}
		for _, h := range settings.Hotkeys {
			if h.Keys != "" && !h.Disabled && h.Scope != config.ScopeApp {
				facts.GlobalShortcuts++
			}
		}
		if v := status.Vertical; v != nil {
			facts.VerticalServer, facts.VerticalPublishing, facts.VerticalError = v.Server, v.Publishing, v.LastError
		}
		if _, err := store.Get("diagnostics-probe"); err != nil && !errors.Is(err, secrets.ErrNotFound) {
			facts.CredentialsErr = err
		}

		private := diagnostics.Private{Secrets: []string{token}}
		for _, id := range control.SecretIDs(c.Config()) {
			if secret, err := store.Get(id); err == nil {
				private.Secrets = append(private.Secrets, secret)
			}
		}
		for _, p := range status.Platforms {
			facts.Destinations = append(facts.Destinations, diagnostics.Destination{
				Enabled: p.Enabled, HasKey: p.HasStreamKey, State: p.State, LastError: p.LastError, Vertical: p.Vertical,
			})
			private.Names = append(private.Names, p.Name)
		}
		private.Names = append(private.Names, status.OBS.Scenes...)
		for _, rule := range obsSettings.SceneRules {
			private.Names = append(private.Names, rule.Scene)
		}
		if home, err := os.UserHomeDir(); err == nil {
			private.Folders = append(private.Folders, home, strings.ReplaceAll(home, `\`, `\\`), filepath.ToSlash(home))
		}
		private.Folders = append(private.Folders, dir)
		if u, err := user.Current(); err == nil {
			_, name, found := strings.Cut(u.Username, `\`)
			if !found {
				name = u.Username
			}
			private.Names = append(private.Names, name, u.Name)
		}
		if host, err := os.Hostname(); err == nil {
			private.Names = append(private.Names, host)
		}

		entries := logs()
		entries = entries[max(len(entries)-reportLines, 0):]
		lines := make([]diagnostics.Line, len(entries))
		for i, e := range entries {
			lines[i] = diagnostics.Line{Time: e.Time, Level: e.Level, Message: e.Message, Details: e.Details}
		}
		checks := diagnostics.Run(facts)
		system := "version " + version + ", " + runtime.GOOS + "/" + runtime.GOARCH + " " + desktop.SystemVersion()
		return api.Diagnosis{Checks: checks, Report: diagnostics.Report(time.Now(), system, checks, lines, private)}
	}
}
