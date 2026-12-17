package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
	"github.com/Y4GoD957/live-delay-controller/internal/logring"
)

// notifyEvery limits how often the same problem raises a notification.
const notifyEvery = time.Minute

var (
	gray   = color.RGBA{R: 120, G: 126, B: 140, A: 255}
	green  = color.RGBA{R: 76, G: 175, B: 125, A: 255}
	blue   = color.RGBA{R: 75, G: 109, B: 217, A: 255}
	purple = color.RGBA{R: 138, G: 99, B: 210, A: 255}
	orange = color.RGBA{R: 224, G: 168, B: 60, A: 255}
	red    = color.RGBA{R: 217, G: 83, B: 79, A: 255}
)

// trayText holds the strings of the tray menu and dialogs.
var trayText = map[string][2]string{ // pt-BR, en
	"open":      {"Abrir Live Delay Controller", "Open Live Delay Controller"},
	"enable":    {"Ativar delay", "Enable delay"},
	"disable":   {"Voltar ao vivo", "Return to live"},
	"toggle":    {"Alternar delay", "Toggle delay"},
	"presets":   {"Delays prontos", "Delay presets"},
	"protect":   {"Proteção contra stream sniping", "Stream sniping protection"},
	"settings":  {"Configurações", "Settings"},
	"exit":      {"Sair", "Exit"},
	"confirm":   {"A transmissão está no ar. Sair agora encerra a live em todas as plataformas. Sair mesmo assim?", "You are broadcasting. Exiting now ends the stream on every platform. Exit anyway?"},
	"offline":   {"sem sinal", "no signal"},
	"update":    {"Há uma nova versão. Veja em Sobre, na janela do aplicativo.", "A new version is available. See About in the application window."},
	"live":      {"ao vivo", "live"},
	"delayed":   {"delay", "delay"},
	"pending":   {"acumulando", "buffering"},
	"arming":    {"armando proteção", "arming protection"},
	"protected": {"protegido", "protected"},
	"degraded":  {"proteção degradada", "protection degraded"},
	"error":     {"erro", "error"},
	"problem":   {"Problema na transmissão", "Streaming problem"},

	"delayTitle":       {"Delay no ar", "Delay on air"},
	"delayBody":        {"Transmitindo com %s s de atraso.", "Broadcasting %s s behind."},
	"liveTitle":        {"Ao vivo", "Live"},
	"liveBody":         {"O delay foi desativado.", "The delay is off."},
	"protectedTitle":   {"Proteção ativa", "Protection active"},
	"protectedBody":    {"A gameplay sai com pelo menos %s s de atraso.", "Gameplay goes out at least %s s late."},
	"obsTitle":         {"OBS", "OBS"},
	"ingestLost":       {"O sinal do OBS parou de chegar.", "The signal from OBS stopped."},
	"websocketLost":    {"A conexão com o OBS WebSocket caiu.", "The OBS WebSocket connection dropped."},
	"destinationTitle": {"Destino", "Destination"},
	"destinationLost":  {"%s desconectou. Tentando reconectar.", "%s disconnected. Retrying."},
	"destinationBack":  {"%s reconectou.", "%s reconnected."},

	"refusedTitle": {"Proteção mantida", "Protection kept"},
	"confirmUnprotect": {"A proteção contra stream sniping está ligada. Removê-la mesmo assim? Quem assiste poderá ver o jogo mais cedo.",
		"Stream sniping protection is on. Remove it anyway? Viewers may see the game sooner."},
	"refusedMenu":     {"A opção não foi executada porque reduziria a proteção. Para isso, desligue a proteção ou use Voltar ao vivo.", "Nothing was done, because it would lower protection. Turn protection off or use Return to live."},
	"refusedShortcut": {"O atalho não foi executado porque pode tirar a proteção. Para permitir, marque “pode desativar a proteção” nele, em Atalhos.", "The shortcut was not run, because it may remove protection. To allow it, tick “may remove protection” on it, under Hotkeys."},
}

type tray struct {
	icon       *desktop.Tray
	controller *control.Controller
	configPath string
	quit       context.CancelFunc
	log        *slog.Logger

	mu       sync.Mutex
	notified map[string]time.Time

	// ask replaces the confirmation dialog in tests.
	ask func(string) bool
}

func (t *tray) confirm(message string) bool {
	if t.ask != nil {
		return t.ask(message)
	}
	return desktop.Confirm(appName, message)
}

// eventMessages are logged warnings that the watcher already reports.
var eventMessages = map[string]bool{
	"output disconnected":        true,
	"OBS WebSocket disconnected": true,
	"ingest connection closed":   true,
}

func newTray(c *control.Controller, configPath string, quit context.CancelFunc, log *slog.Logger) *tray {
	t := &tray{controller: c, configPath: configPath, quit: quit, log: log, notified: map[string]time.Time{}}
	t.icon = &desktop.Tray{State: t.state, Menu: t.menu, Quit: func() { t.exit("operating system") }}
	return t
}

func (t *tray) text(key string) string {
	if t.controller.Settings().Interface.Language == "en" {
		return trayText[key][1]
	}
	return trayText[key][0]
}

func (t *tray) state() (string, color.RGBA) {
	d := t.controller.Delay()
	key, c := "live", green
	switch {
	case d.Protection == "protected":
		key, c = "protected", purple
	case d.Protection == "arming" || d.Protection == "transitioning":
		key, c = "arming", orange
	case d.Protection == "degraded":
		key, c = "degraded", orange
	case d.Protection == "error" || d.State == "error":
		key, c = "error", red
	case d.State == "delayed":
		key, c = "delayed", blue
	case d.State == "buffering" || d.State == "transition":
		key, c = "pending", orange
	case d.State == "idle":
		key, c = "offline", gray
	}
	tip := fmt.Sprintf("%s\n%s", appName, t.text(key))
	if d.RequestedSeconds > 0 {
		tip += fmt.Sprintf(" (%.0f s)", d.RequestedSeconds)
	}
	return tip, c
}

func (t *tray) do(name string, action func() error) func() {
	return func() {
		err := action()
		switch {
		case errors.Is(err, control.ErrForbidden):
			// protection working as intended, not a streaming problem
			t.log.Info("tray action refused to keep protection", "action", name, "error", err)
			t.refused("refusedMenu")
		case err != nil:
			t.log.Warn("tray action failed", "action", name, "error", err)
		}
	}
}

// refused says, in the user's language, why nothing happened.
func (t *tray) refused(body string) {
	t.notify(groupProblems, body, t.text("refusedTitle"), t.text(body))
}

// keeping runs a delay command that must not weaken protection: the menu asks
// for no confirmation. "Return to live" and unticking protection say what they
// do and stay direct.
func (t *tray) keeping(id string, args control.Args) func() error {
	return func() error { return t.controller.ExecuteAllowing(id, args, false) }
}

// leaveProtection asks before an entry removes protection: protected runs after
// the user agrees, otherwise is what the entry does when nothing is protected.
func (t *tray) leaveProtection(protected, otherwise func() error) func() error {
	return func() error {
		if !t.controller.Protected() {
			return otherwise()
		}
		if !t.confirm(t.text("confirmUnprotect")) {
			return nil
		}
		return protected()
	}
}

// open shows the window. page applies only when the window is not open yet.
func (t *tray) open(page string) func() {
	return t.do("open", func() error { return openWindow(t.configPath, page) })
}

// exit quits, asking first if that would cut a broadcast. from says who asked,
// so a report of the application not closing shows whether it was asked to.
func (t *tray) exit(from string) {
	broadcasting := t.controller.Broadcasting()
	t.log.Info("exit requested", "from", from, "broadcasting", broadcasting)
	if broadcasting && !desktop.Confirm(appName, t.text("confirm")) {
		t.log.Info("exit cancelled by the user")
		return
	}
	t.quit()
}

func (t *tray) menu() []desktop.MenuItem {
	c := t.controller
	d := c.Delay()
	status, _ := t.state()

	var presets []desktop.MenuItem
	for _, seconds := range c.Settings().Presets {
		presets = append(presets, desktop.MenuItem{
			Label:   strconv.Itoa(seconds) + " s",
			Checked: d.RequestedSeconds == float64(seconds),
			// below what protection holds would need a confirmation
			Disabled: float64(seconds) > d.MaxSeconds || c.Protected() && float64(seconds) < d.RequestedSeconds,
			Action:   t.do("preset", t.keeping("delay.set", control.Args{"seconds": float64(seconds)})),
		})
	}

	return []desktop.MenuItem{
		{Label: t.text("open"), Default: true, Action: t.open("")},
		{Label: status[len(appName)+1:], Disabled: true},
		{},
		{Label: t.text("enable"), Action: t.do("enable", t.keeping("delay.enable", nil))},
		{Label: t.text("disable"), Action: t.do("disable", t.leaveProtection(c.GoLive, c.Disable))},
		{Label: t.text("toggle"), Action: t.do("toggle", t.keeping("delay.toggle", nil))},
		{Label: t.text("presets"), Submenu: presets},
		{Label: t.text("protect"), Checked: c.Protected(), Action: t.do("protect", t.leaveProtection(c.ToggleProtection, c.ToggleProtection))},
		{},
		{Label: t.text("settings"), Action: t.open("settings")},
		{Label: t.text("exit"), Action: func() { t.exit("tray menu") }},
	}
}

// watch reports changes until ctx ends.
func (t *tray) watch(ctx context.Context) {
	var w watcher
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		for _, n := range w.update(t.controller.Snapshot()) {
			body := n.arg
			if n.body != "" {
				body = t.text(n.body)
				if n.arg != "" {
					body = fmt.Sprintf(body, n.arg)
				}
			}
			t.notify(n.group, n.key, t.text(n.title), body)
		}
	}
}

// logged turns other warnings and errors into notifications.
func (t *tray) logged(e logring.Entry) {
	if (e.Level == "WARN" || e.Level == "ERROR") && !eventMessages[e.Message] {
		// not on the logging goroutine, which may hold controller locks
		go t.notify(groupProblems, e.Message, t.text("problem"), e.Message+"\n"+e.Details)
	}
}

// enabled reports whether the user wants notifications of a group.
func enabled(i config.Interface, group string) bool {
	switch {
	case !i.Notifications:
		return false
	case group == groupDelay:
		return i.NotifyDelay
	case group == groupConnections:
		return i.NotifyConnections
	}
	return true
}

func (t *tray) notify(group, kind, title, text string) {
	if !enabled(t.controller.Settings().Interface, group) {
		return
	}
	t.mu.Lock()
	recent := time.Since(t.notified[kind]) < notifyEvery
	if !recent {
		t.notified[kind] = time.Now()
	}
	t.mu.Unlock()
	if !recent {
		t.icon.Notify(title, text)
	}
}
