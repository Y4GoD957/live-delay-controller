package control

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

// A settings file made by Export.
const (
	backupFormat  = "live-delay-controller-settings"
	backupVersion = 1
)

// ErrBusy refuses a change that must not happen while on air.
var ErrBusy = errors.New("not while OBS sends video, a broadcast is on or protection is armed")

var platformID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Backup is the portable settings file. It never holds stream keys, passwords or
// the API token, and no paths of files on this computer.
type Backup struct {
	Format     string            `json:"format"`
	Version    int               `json:"version"`
	Settings   Settings          `json:"settings"`
	Transition config.Transition `json:"transition"`
	OBS        config.OBS        `json:"obs"`
	Platforms  []config.Platform `json:"platforms"`
}

// Imported says what an import did.
type Imported struct {
	// NeedKey names the destinations added disabled and without a stream key.
	NeedKey []string `json:"needKey"`
}

// Export builds the settings file.
func (c *Controller) Export() (Backup, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	b := Backup{
		Format: backupFormat, Version: backupVersion,
		Settings: settingsOf(c.cfg), Transition: c.cfg.Transition, OBS: c.cfg.OBS,
		Platforms: slices.Clone(c.cfg.Platforms),
	}
	b.Transition.LogoPath, b.Transition.ImagePath, b.Transition.AudioPath = "", "", ""
	// a confirmation is given on one computer and never travels
	b.Settings.Hotkeys = unconfirmed(b.Settings.Hotkeys)
	b.Settings.HotkeyProfiles = slices.Clone(b.Settings.HotkeyProfiles)
	for i := range b.Settings.HotkeyProfiles {
		b.Settings.HotkeyProfiles[i].Hotkeys = unconfirmed(b.Settings.HotkeyProfiles[i].Hotkeys)
	}
	for i, p := range b.Platforms {
		key, err := c.secrets.Get(p.ID)
		if err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return Backup{}, err
		}
		b.Platforms[i].URL = withoutSecrets(p.URL, key)
	}
	return b, nil
}

// unconfirmed copies shortcuts without their confirmations.
func unconfirmed(keys []config.Hotkey) []config.Hotkey {
	keys = slices.Clone(keys)
	for i := range keys {
		keys[i].Confirmed = false
	}
	return keys
}

// withoutSecrets drops what an address may carry besides the server: a user, a
// query and the stream key itself, if it was pasted there too.
func withoutSecrets(address, key string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment = nil, "", false, ""
	out := u.String()
	if len(key) >= 4 {
		out = strings.ReplaceAll(out, key, "")
	}
	return out
}

// Import applies a settings file on top of the current settings, keeping a copy
// of them first. Destinations are added or renamed, never removed. A destination
// that is new, or points to another server, arrives disabled and without a key:
// a file must not be able to send a stored key or the video somewhere else.
func (c *Controller) Import(b Backup) (Imported, error) {
	result := Imported{NeedKey: []string{}}
	if b.Format != backupFormat {
		return result, fmt.Errorf("%w: this is not a settings file of Live Delay Controller", ErrInvalid)
	}
	if b.Version < 1 || b.Version > backupVersion {
		return result, fmt.Errorf("%w: the file was made by a newer version", ErrInvalid)
	}
	if c.CuttingNow() {
		return result, ErrBusy
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	next := c.cfg
	apply(&next, b.Settings)
	next.Transition = b.Transition
	// files on this computer stay as chosen here
	next.Transition.LogoPath, next.Transition.ImagePath, next.Transition.AudioPath =
		c.cfg.Transition.LogoPath, c.cfg.Transition.ImagePath, c.cfg.Transition.AudioPath
	next.OBS = b.OBS
	// a file must not grant what only the user may: shortcuts that remove
	// protection have to be confirmed again on this computer
	if len(b.Settings.HotkeyProfiles) > 0 {
		next.HotkeyProfiles = slices.Clone(b.Settings.HotkeyProfiles)
		next.ActiveHotkeyProfile = b.Settings.ActiveHotkeyProfile
	}
	next.Hotkeys = slices.Clone(next.Hotkeys)
	for i := range next.Hotkeys {
		next.Hotkeys[i].Confirmed = false
	}
	next.HotkeyProfiles = slices.Clone(next.HotkeyProfiles)
	for p := range next.HotkeyProfiles {
		keys := slices.Clone(next.HotkeyProfiles[p].Hotkeys)
		for i := range keys {
			keys[i].Confirmed = false
		}
		next.HotkeyProfiles[p].Hotkeys = keys
	}
	next.Normalize()

	next.Platforms = slices.Clone(c.cfg.Platforms)
	var changed []config.Platform
	for _, p := range b.Platforms {
		i := slices.IndexFunc(next.Platforms, func(have config.Platform) bool { return have.ID == p.ID })
		if i >= 0 {
			key, err := c.secrets.Get(p.ID)
			if err != nil && !errors.Is(err, secrets.ErrNotFound) {
				return result, err
			}
			if p.URL == withoutSecrets(next.Platforms[i].URL, key) {
				p.URL = next.Platforms[i].URL // the same server
				next.Platforms[i] = p
				changed = append(changed, p)
				continue
			}
		}
		if i >= 0 || !platformID.MatchString(p.ID) {
			var raw [8]byte
			if _, err := rand.Read(raw[:]); err != nil {
				return result, err
			}
			p.ID = hex.EncodeToString(raw[:])
		}
		p.Enabled = false
		next.Platforms = append(next.Platforms, p)
		changed = append(changed, p)
		result.NeedKey = append(result.NeedKey, p.Name)
	}

	keys := map[string]string{}
	for _, p := range changed {
		key, err := c.secrets.Get(p.ID)
		if err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return result, err
		}
		keys[p.ID] = key
		if err := destination(p, key).Validate(); err != nil {
			return result, fmt.Errorf("%w: destination %q: %v", ErrInvalid, p.Name, err)
		}
	}
	if err := check(next); err != nil {
		return result, err
	}
	style, err := next.Transition.Style()
	if err != nil {
		return result, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	if err := config.Keep(c.path, ".before-import"); err != nil {
		return result, fmt.Errorf("back up settings: %w", err)
	}
	if err := config.Save(c.path, next); err != nil {
		return result, fmt.Errorf("save settings: %w", err)
	}
	previous := c.cfg
	c.cfg = next
	c.chat.Configure(next.Chat.Enabled, next.Chat.History)

	c.pipeline.Engine.SetCover(app.SlateCover(style, c.pipeline.Logger), next.Transition.Startup)
	if !slices.Equal(previous.Hotkeys, next.Hotkeys) && c.applyHotkeys != nil {
		c.hotkeyProblems = c.applyHotkeys(slices.Clone(next.Hotkeys))
	}
	for _, p := range changed {
		if err := c.pipeline.Outputs.Set(destination(p, keys[p.ID])); err != nil {
			return result, fmt.Errorf("destination %q: %w", p.Name, err)
		}
	}
	if previous.OBS.Enabled != next.OBS.Enabled || previous.OBS.Address != next.OBS.Address {
		return result, c.connectOBS()
	}
	return result, nil
}
