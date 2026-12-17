package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestAuditNamesTheCallerWithoutSecrets(t *testing.T) {
	f := newFixture(t)
	var out bytes.Buffer
	log := slog.New(slog.NewTextHandler(&out, nil))
	f.handler = Handler(f.control, token, nil, Extras{Grants: f.grants, Log: log})
	id, secret, err := f.grants.Issue("Deck", "streamdeck", []string{ScopeRead, ScopeDelay})
	if err != nil {
		t.Fatal(err)
	}

	f.expect(http.StatusOK, "POST", "/api/protection/enable", `{"seconds":30}`)
	f.do("POST", "/api/commands/protection.disable", "", secret)
	f.do("POST", "/api/delay/set", `{"seconds":10}`, "not-a-token")
	f.do("GET", "/api/status", "", secret)

	text := out.String()
	for _, want := range []string{"path=/api/protection/enable status=200 by=window",
		"request refused", "status=403 by=integration kind=streamdeck credential=" + id, "status=401 by=unknown"} {
		if !strings.Contains(text, want) {
			t.Errorf("audit log lacks %q:\n%s", want, text)
		}
	}
	for _, never := range []string{secret, token, "not-a-token", "Bearer", "/api/status"} {
		if strings.Contains(text, never) {
			t.Errorf("audit log contains %q", never)
		}
	}
}
