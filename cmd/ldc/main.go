// Command ldc runs the Live Delay Controller.
//
// "ldc" starts the engine with its tray icon and window. "ldc ui" shows only the
// window, in its own process, so that closing or crashing it never touches the
// broadcast.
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
	"slices"
	"strings"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/api"
	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
	"github.com/Y4GoD957/live-delay-controller/internal/ingest"
	"github.com/Y4GoD957/live-delay-controller/internal/logring"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
	"github.com/Y4GoD957/live-delay-controller/internal/private"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
	"github.com/Y4GoD957/live-delay-controller/internal/slate"
	"github.com/Y4GoD957/live-delay-controller/internal/web"
)

// version is set by release builds with -ldflags "-X main.version=...".
var version = "dev"

const (
	appName     = "Live Delay Controller"
	maxLogBytes = 5 << 20
	logEntries  = 500
	// gcPercent keeps heap headroom small: the buffer is large, long lived and
	// free of pointers, so collecting more often is cheap.
	gcPercent = 25
)

type options struct {
	config    string
	noWindow  bool
	minimized bool
	noTray    bool
	noHotkeys bool
	page      string
	profiling bool
}

func main() {
	args := os.Args[1:]
	ui := len(args) > 0 && args[0] == "ui"
	if ui {
		args = args[1:]
	}

	var o options
	flags := flag.NewFlagSet("ldc", flag.ExitOnError)
	flags.StringVar(&o.config, "config", "", "settings file (default: per-user directory)")
	flags.BoolVar(&o.noWindow, "no-window", false, "do not open the window")
	flags.BoolVar(&o.minimized, "minimized", false, "start in the tray without opening the window")
	flags.BoolVar(&o.noTray, "no-tray", false, "run without tray icon, window or dialogs")
	flags.BoolVar(&o.noHotkeys, "no-hotkeys", false, "do not register global hotkeys")
	flags.StringVar(&o.page, "page", "", "page the window opens on")
	chat := flags.Bool("chat", false, "with ui: the chat in a window of its own")
	flags.BoolVar(&o.profiling, "profiling", false, "serve Go profiles on the local API, behind the token (development)")
	showVersion := flags.Bool("version", false, "print the version")
	remove := flags.Bool("remove-data", false, "delete settings, logs and stored keys, then exit (used by the uninstaller)")
	_ = flags.Parse(args) // ExitOnError

	if *showVersion {
		fmt.Println(version)
		return
	}

	err := resolveConfig(&o)
	if err == nil {
		if *remove {
			err = removeData(o.config)
		} else if ui && *chat {
			err = runChatWindow(o.config)
		} else if ui {
			err = runWindow(o.config, o.page)
		} else {
			err = run(o)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		if !o.noTray {
			desktop.Alert(appName, err.Error())
		}
		os.Exit(1)
	}
}

func resolveConfig(o *options) error {
	if o.config == "" {
		dir, err := config.DefaultDir()
		if err != nil {
			return err
		}
		o.config = filepath.Join(dir, "config.json")
	}
	path, err := filepath.Abs(o.config)
	o.config = path
	return err
}

func dashboardURL(address, token, page string) string {
	u := "http://" + address + "/#token=" + token
	if page != "" {
		u += "&page=" + page
	}
	return u
}

// runWindow shows the interface of a running engine.
func runWindow(configPath, page string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	dir := filepath.Dir(configPath)
	release, first, err := desktop.Instance(configPath + "|window")
	// Another window process holds the slot. If its window is open, show it. If it
	// is not (it is still starting, or it was just closed and is exiting), wait for
	// it to end, so a "show" sent right after a "hide" opens a window instead of
	// being lost.
	for deadline := time.Now().Add(3 * time.Second); err == nil && !first; {
		if desktop.FocusWindow(appName, configPath) || time.Now().After(deadline) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
		release, first, err = desktop.Instance(configPath + "|window")
	}
	if err != nil {
		return err
	}
	defer release()

	// read from the file, so the token never appears on a command line
	token, err := loadToken(filepath.Join(dir, "api-token"))
	if err != nil {
		return fmt.Errorf("API token: %w", err)
	}
	state := filepath.Join(dir, "window.json")
	if page == "" && desktop.LoadWindowState(state).Compact {
		page = "compact"
	}
	address := dashboardURL(cfg.APIAddress, token, page)
	// read again at the time of use: the settings may change while it is open
	preference := func(read func(config.Interface) bool) bool {
		current, err := config.Load(configPath)
		return err == nil && read(current.Interface)
	}
	err = desktop.Window{
		Title:     appName,
		URL:       address,
		DataDir:   filepath.Join(dir, "webview2"),
		StateFile: state,
		Key:       configPath,
		OpenChat: func() {
			go func() { _ = startWindowProcess(configPath, "-chat") }()
		},
		MinimizeToTray: func() bool { return preference(func(i config.Interface) bool { return i.MinimizeToTray }) },
		Closed: func() {
			if preference(func(i config.Interface) bool { return !i.CloseToTray }) {
				requestQuit(cfg.APIAddress, token)
			}
		},
	}.Run()
	if errors.Is(err, desktop.ErrNoWebView) {
		return withoutWebView(cfg.Interface.Language, address)
	}
	return err
}

// requestQuit asks the running engine to exit. If it is already gone there is
// nothing to do.
func requestQuit(address, token string) {
	req, err := http.NewRequest(http.MethodPost, "http://"+address+"/api/app/quit", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err == nil {
		res.Body.Close()
	}
}

// openWindow starts the window process, or brings an open window forward.
func openWindow(configPath, page string) error {
	if desktop.FocusWindow(appName, configPath) {
		return nil
	}
	if !slices.Contains(control.WindowPages, page) {
		page = ""
	}
	return startWindowProcess(configPath, "-page", page)
}

// startWindowProcess runs "ldc ui" for these settings.
func startWindowProcess(configPath string, args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, append([]string{"ui", "-config", configPath}, args...)...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open window: %w", err)
	}
	return cmd.Process.Release()
}

// chatTitle is the title of the chat window, which tells it from the main one.
const chatTitle = appName + " - Chat"

// runChatWindow shows the chat on its own. It stays open while the main window
// is hidden, and the engine closes it on exit.
func runChatWindow(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	dir := filepath.Dir(configPath)
	release, first, err := desktop.Instance(configPath + "|chat")
	if err != nil {
		return err
	}
	if !first {
		desktop.FocusWindow(chatTitle, configPath)
		return nil
	}
	defer release()
	token, err := loadToken(filepath.Join(dir, "api-token"))
	if err != nil {
		return fmt.Errorf("API token: %w", err)
	}
	return desktop.Window{
		Title:     chatTitle,
		URL:       "http://" + cfg.APIAddress + "/?popout=1#token=" + token,
		DataDir:   filepath.Join(dir, "webview2"),
		StateFile: filepath.Join(dir, "chatwindow.json"),
		Key:       configPath,
		Bare:      true,
	}.Run()
}

func run(o options) (runErr error) {
	release, first, err := desktop.Instance(o.config)
	if err != nil {
		return err
	}
	if !first {
		if o.noTray {
			return errors.New("the controller is already running with these settings")
		}
		return openWindow(o.config, o.page) // starting it again just shows it
	}
	defer release()
	// the installer and uninstaller wait for this to disappear
	unmark, err := desktop.Marker("LiveDelayControllerRunning")
	if err != nil {
		return err
	}
	defer unmark()

	dir := filepath.Dir(o.config)
	// before the settings are created, which ends the only sign of a first start
	orphaned, err := discardOrphanAuthorization(o.config)
	if err != nil {
		return fmt.Errorf("discard integration credentials of an earlier installation: %w", err)
	}
	cfg, recovered, err := config.Recover(o.config)
	if err != nil {
		return err
	}
	ring := logring.New(logEntries)
	log, closeLog, err := newLogger(filepath.Join(dir, "logs", "ldc.log"), cfg.LogLevel, ring)
	if err != nil {
		return err
	}
	defer closeLog()
	// a startup that fails says so in the log too, without the settings folder
	defer func() {
		if runErr != nil {
			log.Error("stopped with an error", "error", strings.ReplaceAll(runErr.Error(), dir, "<settings>"))
		}
	}()
	// deferred before everything started below, so it also covers their closing
	end := &closing{log: log, stacks: filepath.Join(dir, "logs", "shutdown-stacks.txt"), limit: stallLimit}
	defer end.done()
	debug.SetGCPercent(gcPercent)
	log.Info("starting", "version", version)
	if orphaned {
		log.Warn("integration credentials of an earlier installation were discarded")
	}
	if recovered != "" {
		log.Warn("settings recovered", "details", recovered)
	}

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
		Cover:        app.SlateCover(style, log),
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
		Second: cfg.Vertical.Enabled,
	})
	controller, err := control.New(pipeline, cfg, o.config, store)
	if err != nil {
		return err
	}

	ingestListener, err := net.Listen("tcp", cfg.IngestAddress)
	if err != nil {
		return portError(cfg.Interface.Language, "ingest", cfg.IngestAddress, err)
	}
	var verticalListener net.Listener
	if cfg.Vertical.Enabled {
		verticalListener, err = net.Listen("tcp", cfg.Vertical.Address)
		if err != nil {
			ingestListener.Close()
			return portError(cfg.Interface.Language, "ingest", cfg.Vertical.Address, err)
		}
	}
	apiListener, err := net.Listen("tcp", cfg.APIAddress)
	if err != nil {
		ingestListener.Close()
		return portError(cfg.Interface.Language, "API", cfg.APIAddress, err)
	}
	ui, err := web.Files()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go controller.Sample(ctx)
	go controller.Supervise(ctx)
	go controller.RunOBS(ctx)
	go controller.RunStreamerbot(ctx)

	autostart := desktop.Autostart{Name: "LiveDelayController", Args: []string{"-minimized"}}
	// integration credentials live in their own file, outside the settings, so
	// backups and exports never carry them
	grants := api.LoadGrants(filepath.Join(dir, "integrations.json"))
	if grants.LoadErr != nil {
		log.Warn("integrations are refused until new credentials are issued", "error", grants.LoadErr)
	}
	extras := api.Extras{Version: version, Log: log, Logs: ring.Entries, FindOBS: desktop.FindOBS, Profiling: o.profiling, Grants: grants}
	if o.profiling {
		runtime.SetMutexProfileFraction(100)
		runtime.SetBlockProfileRate(int(time.Millisecond))
		log.Info("profiling enabled")
	}
	if runtime.GOOS == "windows" {
		extras.Autostart = autostart
		extras.StreamDeck = desktop.BundledStreamDeckPlugin()
	}
	var tray *tray
	if !o.noTray {
		tray = newTray(controller, o.config, stop, log)
		extras.Quit = func() {
			if ctx.Err() == nil {
				tray.exit("window or script")
			}
		}
	}
	extras.Updates = newUpdater(filepath.Join(dir, "updates"), controller, extras.Quit, log)
	go checkUpdates(ctx, extras.Updates, controller, tray)
	extras.Diagnose = diagnose(controller, store, dir, token, ring.Entries)
	server := newHTTPServer(api.Handler(controller, token, ui, extras), log)
	serveErr := make(chan error, 1)
	go func() {
		if err := server.Serve(apiListener); !errors.Is(err, http.ErrServerClosed) {
			serveErr <- fmt.Errorf("API server: %w", err)
			stop()
		}
	}()

	keys := &shortcuts{ctx: ctx, controller: controller, log: log, configPath: o.config}
	// the window commands exist whether or not the shortcuts do
	if !o.noTray {
		keys.desktopCommands.Do(keys.registerDesktopCommands)
	}
	if !o.noHotkeys {
		if tray != nil {
			keys.refused = func() { tray.refused("refusedShortcut") }
		}
		controller.UseHotkeys(keys.apply)
		defer func() {
			end.step("hotkeys")
			keys.close()
		}()
	}

	trayDone := make(chan struct{})
	if o.noTray {
		close(trayDone)
		// printed, never logged: the address carries the token
		fmt.Printf("\nOBS server:  rtmp://%s/%s   (any stream key)\nDashboard:   %s\nSettings:    %s\nPress Ctrl+C to stop. This ends the broadcast.\n\n",
			cfg.IngestAddress, cfg.IngestApp, dashboardURL(apiListener.Addr().String(), token, ""), o.config)
	} else {
		ring.OnEntry(tray.logged)
		go tray.watch(ctx)
		go func() {
			defer close(trayDone)
			if err := tray.icon.Run(ctx); err != nil {
				log.Error("tray icon unavailable", "error", err)
				stop() // without it there would be no way to quit
			}
		}()
		if !o.noWindow && !o.minimized && !cfg.Interface.StartMinimized {
			if err := openWindow(o.config, o.page); err != nil {
				log.Warn("could not open the window", "error", err)
			}
		}
	}

	// the media engine closes inside Run once ctx ends
	engineClosing := make(chan struct{})
	context.AfterFunc(ctx, func() {
		defer close(engineClosing)
		end.step("media engine")
	})
	runErr = pipeline.RunLanes(ctx, ingestListener, verticalListener)
	stop()
	<-engineClosing
	end.step("tray icon")
	<-trayDone
	if !o.noTray {
		end.step("window")
		desktop.CloseWindow(appName, o.config)
		desktop.CloseWindow(chatTitle, o.config)
	}

	// commands still waiting for the window fail now instead of holding the exit
	controller.CloseWindowChannel()
	end.step("API server")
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

func newHTTPServer(handler http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

// optional ignores write errors: a windowed program has no standard error.
type optional struct{ w io.Writer }

func (o optional) Write(p []byte) (int, error) {
	_, _ = o.w.Write(p)
	return len(p), nil
}

func newLogger(path, level string, ring *logring.Ring) (*slog.Logger, func(), error) {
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
	handler := slog.NewTextHandler(io.MultiWriter(f, optional{os.Stderr}), &slog.HandlerOptions{Level: l})
	return slog.New(ring.Handler(handler)), func() { f.Close() }, nil
}

// loadToken returns the API token, creating it on first run.
func loadToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		if token := strings.TrimSpace(string(data)); len(token) >= 32 {
			restrict(path) // files written by earlier versions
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
	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		return "", err
	}
	restrict(path)
	return token, nil
}

// restrict limits a credential file to this user. A drive without permissions
// must not stop the application, so a failure is only reported.
func restrict(path string) {
	if err := private.File(path); err != nil {
		slog.Warn("credential file permissions", "error", err)
	}
}

func openBrowser(url string) error {
	if runtime.GOOS != "windows" {
		return errors.New("open the dashboard address manually")
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
