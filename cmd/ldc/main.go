// Command ldc runs the Live Delay Controller.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/api"
	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/hotkeys"
	"github.com/Y4GoD957/live-delay-controller/internal/ingest"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
	"github.com/Y4GoD957/live-delay-controller/internal/slate"
	"github.com/Y4GoD957/live-delay-controller/internal/web"
)

const (
	maxLogBytes = 5 << 20
	// gcPercent keeps heap headroom small: the buffer is large, long lived and
	// free of pointers, so collecting more often is cheap.
	gcPercent = 25
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "", "settings file (default: per-user directory)")
	noBrowser := flag.Bool("no-browser", false, "do not open the dashboard")
	noHotkeys := flag.Bool("no-hotkeys", false, "do not register global hotkeys")
	flag.Parse()

	if *configPath == "" {
		dir, err := config.DefaultDir()
		if err != nil {
			return err
		}
		*configPath = filepath.Join(dir, "config.json")
	}
	dir := filepath.Dir(*configPath)

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	log, closeLog, err := newLogger(filepath.Join(dir, "logs", "ldc.log"), cfg.LogLevel)
	if err != nil {
		return err
	}
	defer closeLog()
	debug.SetGCPercent(gcPercent)

	store, err := secrets.System()
	if err != nil {
		return err
	}
	token, err := loadToken(filepath.Join(dir, "api-token"))
	if err != nil {
		return fmt.Errorf("API token: %w", err)
	}

	style, err := cfg.Transition.Style()
	if err != nil {
		// a missing logo must not keep the protection screen from working
		log.Warn("transition screen: using the default appearance", "error", err)
		style = slate.DefaultStyle()
	}

	pipeline := app.New(app.Options{
		Cover:        app.SlateCover(style),
		StartupCover: cfg.Transition.Startup,
		Ingest:       ingest.Config{App: cfg.IngestApp},
		MaxDelay:     time.Duration(cfg.MaxDelaySeconds) * time.Second,
		MaxBytes:     int64(cfg.MaxBufferMB) << 20,
		Retry: output.Policy{
			InitialBackoff: time.Duration(cfg.RetryInitialSeconds) * time.Second,
			MaxBackoff:     time.Duration(cfg.RetryMaxSeconds) * time.Second,
			MaxAttempts:    cfg.RetryMaxAttempts,
		},
		Logger: log,
	})
	controller, err := control.New(pipeline, cfg, *configPath, store)
	if err != nil {
		return err
	}

	ingestListener, err := net.Listen("tcp", cfg.IngestAddress)
	if err != nil {
		return fmt.Errorf("ingest %s (is the controller or another RTMP server already running?): %w", cfg.IngestAddress, err)
	}
	apiListener, err := net.Listen("tcp", cfg.APIAddress)
	if err != nil {
		ingestListener.Close()
		return fmt.Errorf("API %s: %w", cfg.APIAddress, err)
	}
	ui, err := web.Files()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go controller.Sample(ctx)
	go controller.RunOBS(ctx)
	go controller.Supervise(ctx)

	server := newHTTPServer(controller, token, ui, log)
	serveErr := make(chan error, 1)
	go func() {
		if err := server.Serve(apiListener); !errors.Is(err, http.ErrServerClosed) {
			serveErr <- fmt.Errorf("API server: %w", err)
			stop()
		}
	}()

	if !*noHotkeys {
		bindings, problems := bindHotkeys(cfg.Hotkeys, controller, log)
		listener, conflicts := hotkeys.Listen(ctx, bindings)
		defer listener.Wait()
		for _, p := range append(problems, conflicts...) {
			log.Warn("hotkey not registered", "error", p)
		}
	}

	// printed, never logged: the address carries the token
	dashboard := "http://" + apiListener.Addr().String() + "/#token=" + token
	fmt.Printf("\nOBS server:  rtmp://%s/%s   (any stream key)\nDashboard:   %s\nSettings:    %s\nPress Ctrl+C to stop. This ends the broadcast.\n\n",
		cfg.IngestAddress, cfg.IngestApp, dashboard, *configPath)
	if !*noBrowser {
		if err := openBrowser(dashboard); err != nil {
			log.Warn("could not open the browser", "error", err)
		}
	}

	runErr := pipeline.Run(ctx, ingestListener)
	stop()

	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		log.Warn("API shutdown", "error", err)
	}
	select {
	case err := <-serveErr:
		runErr = errors.Join(runErr, err)
	default:
	}
	return runErr
}

func newHTTPServer(c *control.Controller, token string, ui fs.FS, log *slog.Logger) *http.Server {
	return &http.Server{
		Handler:           api.Handler(c, token, ui),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

func bindHotkeys(keys []config.Hotkey, c *control.Controller, log *slog.Logger) (bindings []hotkeys.Binding, problems []error) {
	for _, h := range keys {
		if h.Keys == "" {
			continue // disabled
		}
		combo, err := hotkeys.Parse(h.Keys)
		if err != nil {
			problems = append(problems, err)
			continue
		}

		var action func() error
		switch h.Action {
		case "enable":
			action = func() error { return c.Enable(time.Duration(h.Seconds) * time.Second) }
		case "disable":
			action = c.Disable
		case "protect":
			action = c.ToggleProtection
		default:
			action = c.Toggle
		}
		bindings = append(bindings, hotkeys.Binding{Combo: combo, Label: h.Keys, Action: func() {
			if err := action(); err != nil {
				log.Warn("hotkey failed", "keys", h.Keys, "error", err)
				return
			}
			log.Info("hotkey", "keys", h.Keys, "action", h.Action)
		}})
	}
	return bindings, problems
}

func newLogger(path, level string) (*slog.Logger, func(), error) {
	var l slog.Level
	if err := l.UnmarshalText([]byte(strings.ToUpper(level))); err != nil {
		return nil, nil, fmt.Errorf("logLevel %q: %w", level, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, err
	}
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		if err := os.Rename(path, path+".1"); err != nil {
			return nil, nil, err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, nil, err
	}
	handler := slog.NewTextHandler(io.MultiWriter(os.Stderr, f), &slog.HandlerOptions{Level: l})
	return slog.New(handler), func() { f.Close() }, nil
}

// loadToken returns the API token, creating it on first run.
func loadToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		if token := strings.TrimSpace(string(data)); len(token) >= 32 {
			return token, nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw[:])
	return token, os.WriteFile(path, []byte(token+"\n"), 0o600)
}

func openBrowser(url string) error {
	if runtime.GOOS != "windows" {
		return errors.New("open the dashboard address manually")
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
