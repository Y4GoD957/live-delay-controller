package control

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/obs"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

// obsSecret is the credential store entry of the WebSocket password.
const obsSecret = "obs-websocket"

// OBSSettings is the OBS configuration as exposed to clients. Password is only
// ever received: an empty one keeps what is stored.
type OBSSettings struct {
	config.OBS
	Password       string     `json:"password,omitempty"`
	ForgetPassword bool       `json:"forgetPassword,omitempty"`
	HasPassword    bool       `json:"hasPassword"`
	Status         obs.Status `json:"status"`
}

// RunOBS follows OBS until ctx is cancelled.
func (c *Controller) RunOBS(ctx context.Context) {
	c.obs.Run(ctx)
}

// listed copies the settings with their list never nil: the form clients get,
// and so the one revisions are computed from.
func listed(o config.OBS) config.OBS {
	o.SceneRules = append([]config.SceneRule{}, o.SceneRules...)
	return o
}

// OBS returns the settings, without the password, and the connection status.
func (c *Controller) OBS() OBSSettings {
	c.mu.Lock()
	settings := listed(c.cfg.OBS)
	c.mu.Unlock()

	password, err := c.secrets.Get(obsSecret)
	return OBSSettings{OBS: settings, HasPassword: err == nil && password != "", Status: c.obs.Status()}
}

// SetOBS saves the settings and reconnects.
func (c *Controller) SetOBS(s OBSSettings, base ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if stale(base, listed(c.cfg.OBS)) {
		return ErrStale
	}

	next := c.cfg
	next.OBS = s.OBS
	if err := next.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	switch {
	case s.ForgetPassword:
		if err := c.secrets.Delete(obsSecret); err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return err
		}
	case s.Password != "":
		if err := c.secrets.Set(obsSecret, s.Password); err != nil {
			return err
		}
	}
	if err := config.Save(c.path, next); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	reconnect := s.Password != "" || s.ForgetPassword ||
		c.cfg.OBS.Enabled != next.OBS.Enabled || c.cfg.OBS.Address != next.OBS.Address
	c.cfg = next
	if reconnect {
		return c.connectOBS()
	}
	return nil
}

func (c *Controller) connectOBS() error {
	if !c.cfg.OBS.Enabled {
		c.obs.Configure(obs.Settings{})
		return nil
	}
	password, err := c.secrets.Get(obsSecret)
	if err != nil && !errors.Is(err, secrets.ErrNotFound) {
		return err
	}
	c.obs.Configure(obs.Settings{Address: c.cfg.OBS.Address, Password: password})
	return nil
}

// sceneChanged applies the rule of a scene. A rule never lifts or weakens
// protection that the user armed.
func (c *Controller) sceneChanged(scene string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.cfg.OBS.SceneAutomation {
		return
	}
	i := slices.IndexFunc(c.cfg.OBS.SceneRules, func(r config.SceneRule) bool { return r.Scene == scene })
	if i < 0 {
		return
	}
	rule := c.cfg.OBS.SceneRules[i]
	log := c.pipeline.Logger.With("scene", scene, "action", rule.Action)
	d := time.Duration(rule.Seconds) * time.Second

	status := c.pipeline.Engine.Status(time.Now())
	protected := status.Protection != delay.ProtectionDisabled
	if protected && !c.armedByScene && (rule.Action != "protect" || d != 0 && d < status.Requested) {
		log.Warn("scene rule ignored: protection was armed manually")
		return
	}

	var err error
	switch rule.Action {
	case "protect":
		if !protected {
			c.armedByScene = true
			if d == 0 {
				d = time.Duration(c.cfg.ProtectionDelaySeconds) * time.Second
			}
		}
		if protected && d != 0 && d < status.Requested {
			// a rule lowering what a rule had armed, as configured
			err = c.protectWith(d, c.pipeline.Engine.ChangeProtection)
		} else {
			err = c.protect(d)
		}
	case "delay":
		if d == 0 {
			d = time.Duration(c.cfg.DefaultDelaySeconds) * time.Second
		}
		c.pipeline.Engine.Unprotect(time.Now())
		err = c.setDelay(d)
	default:
		// only reached without protection, or with what a rule had armed
		c.pipeline.Engine.GoLive(time.Now())
	}
	if err != nil {
		log.Warn("scene rule failed", "error", err)
		return
	}
	log.Info("scene rule applied")
}

// SecretIDs lists the credential store entries that belong to these settings.
func SecretIDs(cfg config.Config) []string {
	ids := []string{obsSecret, streamerbotSecret}
	for _, p := range cfg.Platforms {
		ids = append(ids, p.ID)
	}
	return ids
}
