package control

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/chat"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
	"github.com/Y4GoD957/live-delay-controller/internal/streamerbot"
)

// streamerbotSecret is the credential store entry of the WebSocket password.
const streamerbotSecret = "streamerbot-websocket"

// commandsPerWindow bounds how fast actions may drive the application: a chat
// command bound to one of them must not be able to flood it.
const (
	commandsPerWindow = 10
	commandWindow     = 10 * time.Second
)

// StreamerbotSettings is the Streamer.bot connection as exposed to clients.
// Password is only ever received: an empty one keeps what is stored.
type StreamerbotSettings struct {
	config.Streamerbot
	Password         string             `json:"password,omitempty"`
	ForgetPassword   bool               `json:"forgetPassword,omitempty"`
	ConfirmSensitive bool               `json:"confirmSensitive,omitempty"`
	HasPassword      bool               `json:"hasPassword"`
	Status           streamerbot.Status `json:"status"`
}

// scoped copies the settings with their list never nil, as clients get them.
func scoped(b config.Streamerbot) config.Streamerbot {
	b.Scopes = append([]string{}, b.Scopes...)
	return b
}

// Streamerbot returns the settings, without the password, and the status.
func (c *Controller) Streamerbot() StreamerbotSettings {
	c.mu.Lock()
	settings := scoped(c.cfg.Streamerbot)
	c.mu.Unlock()
	password, err := c.secrets.Get(streamerbotSecret)
	return StreamerbotSettings{Streamerbot: settings, HasPassword: err == nil && password != "", Status: c.bot.Status()}
}

// SetStreamerbot saves the settings and reconnects. Letting Streamer.bot remove
// protection needs its own confirmation.
func (c *Controller) SetStreamerbot(s StreamerbotSettings, base ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if stale(base, scoped(c.cfg.Streamerbot)) {
		return ErrStale
	}

	next := c.cfg
	next.Streamerbot = s.Streamerbot
	if slices.Contains(next.Streamerbot.Scopes, ScopeSensitive) && !slices.Contains(c.cfg.Streamerbot.Scopes, ScopeSensitive) &&
		!s.ConfirmSensitive {
		return fmt.Errorf("%w: allowing it to remove protection needs confirmation", ErrInvalid)
	}
	if err := next.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	switch {
	case s.ForgetPassword:
		if err := c.secrets.Delete(streamerbotSecret); err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return err
		}
	case s.Password != "":
		if err := c.secrets.Set(streamerbotSecret, s.Password); err != nil {
			return err
		}
	}
	if err := config.Save(c.path, next); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	reconnect := s.Password != "" || s.ForgetPassword ||
		c.cfg.Streamerbot.Enabled != next.Streamerbot.Enabled || c.cfg.Streamerbot.Address != next.Streamerbot.Address
	c.cfg = next
	if reconnect {
		return c.connectStreamerbot()
	}
	return nil
}

func (c *Controller) connectStreamerbot() error {
	if !c.cfg.Streamerbot.Enabled {
		c.bot.Configure(streamerbot.Settings{})
		return nil
	}
	password, err := c.secrets.Get(streamerbotSecret)
	if err != nil && !errors.Is(err, secrets.ErrNotFound) {
		return err
	}
	c.bot.Configure(streamerbot.Settings{Address: c.cfg.Streamerbot.Address, Password: password})
	return nil
}

func (c *Controller) newStreamerbot() *streamerbot.Client {
	return streamerbot.New(streamerbot.Handlers{
		Chat: func(platform, author, text string) {
			// the feed refuses what it must: chat off, too fast, empty
			_ = c.chat.Publish(chat.Message{Platform: platform, Author: author, Text: text}, time.Now())
		},
		Command: c.botCommand,
		Connected: func() {
			c.mu.Lock()
			c.botRevision = "" // send the state again
			c.mu.Unlock()
		},
	}, c.pipeline.Logger)
}

// botCommand runs the command named by an action, within the permissions given
// to the connection.
func (c *Controller) botCommand(id, value string) {
	c.mu.Lock()
	scopes := slices.Clone(c.cfg.Streamerbot.Scopes)
	now := time.Now()
	c.botRecent = slices.DeleteFunc(c.botRecent, func(t time.Time) bool { return now.Sub(t) > commandWindow })
	tooFast := len(c.botRecent) >= commandsPerWindow
	if !tooFast {
		c.botRecent = append(c.botRecent, now)
	}
	c.mu.Unlock()

	log := c.pipeline.Logger.With("command", id)
	if tooFast {
		log.Warn("Streamer.bot command ignored: too many in a short time")
		return
	}
	args, err := commandArgs(id, value)
	if err == nil {
		err = c.ExecuteScoped(scopes, id, args)
	}
	if err != nil {
		log.Warn("Streamer.bot command refused", "error", err)
		return
	}
	log.Info("Streamer.bot command")
}

// commandArgs reads the word after the command in an action name.
func commandArgs(id, value string) (Args, error) {
	if value == "" {
		return Args{}, nil
	}
	switch id {
	case "delay.enable", "delay.set", "delay.increase", "delay.decrease", "protection.enable":
		seconds, err := strconv.ParseFloat(strings.TrimSuffix(value, "s"), 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %q is not a number of seconds", ErrInvalid, value)
		}
		return Args{"seconds": seconds}, nil
	case "delay.preset":
		return Args{"preset": value}, nil
	case "window.navigate":
		return Args{"page": value}, nil
	case "window.compact", "window.onTop":
		return Args{"mode": value}, nil
	}
	return nil, fmt.Errorf("%w: %s takes no value", ErrInvalid, id)
}

// RunStreamerbot follows Streamer.bot until ctx is cancelled, telling it when
// the state changes.
func (c *Controller) RunStreamerbot(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.notifyStreamerbot(ctx)
			}
		}
	}()
	c.bot.Run(ctx)
}

func (c *Controller) notifyStreamerbot(ctx context.Context) {
	if !c.bot.Status().Connected {
		return
	}
	state, revision := c.State()
	c.mu.Lock()
	allowed := slices.Contains(c.cfg.Streamerbot.Scopes, ScopeRead)
	changed := revision != c.botRevision
	c.botRevision = revision
	c.mu.Unlock()
	if !allowed || !changed {
		return
	}
	connected := 0
	destinations := make([]string, len(state.Destinations))
	for i, d := range state.Destinations {
		if d.State == "connected" {
			connected++
		}
		destinations[i] = d.Name + ": " + d.State
	}
	presets := make([]string, len(state.Presets))
	for i, p := range state.Presets {
		presets[i] = p.Name
		if p.Name == "" {
			presets[i] = strconv.Itoa(p.Seconds) + " s"
		}
	}
	c.bot.NotifyState(ctx, map[string]any{
		"ldcMode": state.Mode, "ldcDelay": int(state.RequestedSeconds), "ldcProtection": state.Protection,
		"ldcObsVideo": state.OBSVideo, "ldcObsConnected": state.OBSConnected, "ldcBroadcasting": state.Broadcasting,
		"ldcDestinationStates": strings.Join(destinations, ", "), "ldcBypassOutputs": state.BypassOutputs,
		"ldcDestinationsConnected": connected, "ldcDestinations": len(state.Destinations),
		"ldcPresets": strings.Join(presets, ", "),
	})
}
