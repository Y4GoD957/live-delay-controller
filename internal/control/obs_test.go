package control

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func newController(t *testing.T) (*Controller, *secrets.Memory, string) {
	t.Helper()
	cfg := config.Default()
	cfg.OBS.SceneAutomation = true
	cfg.OBS.SceneRules = []config.SceneRule{
		{Scene: "Ranked", Action: "protect", Seconds: 120},
		{Scene: "Casual", Action: "delay", Seconds: 10},
		{Scene: "Chat", Action: "live"},
	}
	path := filepath.Join(t.TempDir(), "config.json")
	store := &secrets.Memory{}
	pipeline := app.New(app.Options{
		MaxDelay: 5 * time.Minute, MaxBytes: 1 << 20, Retry: output.DefaultPolicy(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	c, err := New(pipeline, cfg, path, store)
	if err != nil {
		t.Fatal(err)
	}
	return c, store, path
}

func (c *Controller) expect(t *testing.T, seconds float64, protection delay.Protection) {
	t.Helper()
	s := c.Delay()
	if s.RequestedSeconds != seconds || (s.Protection == string(delay.ProtectionDisabled)) != (protection == delay.ProtectionDisabled) {
		t.Fatalf("requested %v protection %s, want %v %s", s.RequestedSeconds, s.Protection, seconds, protection)
	}
}

func TestSceneRules(t *testing.T) {
	c, _, _ := newController(t)

	c.sceneChanged("Ranked")
	c.expect(t, 120, delay.ProtectionArming)
	c.sceneChanged("Unknown")
	c.expect(t, 120, delay.ProtectionArming)
	c.sceneChanged("Chat") // protection armed by a rule can be lifted by one
	c.expect(t, 0, delay.ProtectionDisabled)
	c.sceneChanged("Casual")
	c.expect(t, 10, delay.ProtectionDisabled)
}

func TestSceneRulesNeverWeakenManualProtection(t *testing.T) {
	c, _, _ := newController(t)
	if err := c.Protect(60 * time.Second); err != nil {
		t.Fatal(err)
	}
	for _, scene := range []string{"Chat", "Casual"} {
		c.sceneChanged(scene)
		c.expect(t, 60, delay.ProtectionArming)
	}
	c.sceneChanged("Ranked") // asks for more: allowed
	c.expect(t, 120, delay.ProtectionArming)
	c.sceneChanged("Chat")
	c.expect(t, 120, delay.ProtectionArming)
}

func TestSceneAutomationIsOptIn(t *testing.T) {
	c, _, _ := newController(t)
	s := c.OBS()
	s.SceneAutomation = false
	if err := c.SetOBS(s); err != nil {
		t.Fatal(err)
	}
	c.sceneChanged("Ranked")
	c.expect(t, 0, delay.ProtectionDisabled)
}

func TestOBSPasswordIsNeverReturnedOrSaved(t *testing.T) {
	c, store, path := newController(t)
	s := c.OBS()
	s.Password = "very-secret-password"
	if err := c.SetOBS(s); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(obsSecret); err != nil || got != "very-secret-password" {
		t.Fatalf("stored %q, %v", got, err)
	}
	if out := c.OBS(); out.Password != "" || !out.HasPassword {
		t.Errorf("settings = %+v", out)
	}
	if data := readFile(t, path); strings.Contains(data, "very-secret-password") {
		t.Error("password written to the settings file")
	}
}

func TestOBSAddressMustBeLocal(t *testing.T) {
	c, _, _ := newController(t)
	s := c.OBS()
	s.Address = "192.168.1.10:4455"
	if err := c.SetOBS(s); err == nil {
		t.Error("accepted a remote address")
	}
}
