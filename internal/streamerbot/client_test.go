package streamerbot

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const password, salt, challenge = "secret-password", "c2FsdA==", "Y2hhbGxlbmdl"

// fake speaks the documented protocol: Hello, Authenticate, Subscribe, then the
// events given. Requests received later are reported.
func fake(t *testing.T, events []map[string]any, requests chan<- map[string]any) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx := r.Context()
		_ = wsjson.Write(ctx, conn, map[string]any{"request": "Hello", "info": map[string]string{"version": "1.0.0"},
			"authentication": map[string]string{"salt": salt, "challenge": challenge}})
		var auth struct{ Request, ID, Authentication string }
		if wsjson.Read(ctx, conn, &auth) != nil {
			return
		}
		status := "ok"
		if auth.Request != "Authenticate" || auth.Authentication != authentication(password, salt, challenge) {
			status = "error"
		}
		_ = wsjson.Write(ctx, conn, map[string]string{"status": status, "id": auth.ID})
		var subscribe struct {
			Request, ID string
			Events      map[string][]string
		}
		if wsjson.Read(ctx, conn, &subscribe) != nil || subscribe.Request != "Subscribe" || len(subscribe.Events) != 4 {
			return
		}
		_ = wsjson.Write(ctx, conn, map[string]string{"status": "ok", "id": subscribe.ID})
		for _, e := range events {
			_ = wsjson.Write(ctx, conn, e)
		}
		for {
			var request map[string]any
			if wsjson.Read(ctx, conn, &request) != nil {
				return
			}
			requests <- request
		}
	}))
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://")
}

func event(source, kind string, data map[string]any) map[string]any {
	return map[string]any{"event": map[string]string{"source": source, "type": kind}, "data": data}
}

func TestReceivesChatAndCommandsAndSendsState(t *testing.T) {
	user := func(name string) map[string]string { return map[string]string{"name": name} }
	requests := make(chan map[string]any, 4)
	address := fake(t, []map[string]any{
		event("Twitch", "ChatMessage", map[string]any{"user": user("ana"), "text": "oi"}),
		event("YouTube", "Message", map[string]any{"user": user("bia"), "message": "olá"}),
		// another shape in a field must not end the connection
		event("Kick", "ChatMessage", map[string]any{"user": user("caio"), "text": "e aí", "message": map[string]int{"x": 1}}),
		event("Raw", "Action", map[string]any{"name": "Some other action"}),
		event("Raw", "Action", map[string]any{"name": "LDC state"}),
		event("Raw", "Action", map[string]any{"name": "ldc delay.preset Ranked game"}),
	}, requests)

	got := make(chan string, 8)
	var c *Client
	c = New(Handlers{
		Chat:      func(platform, author, text string) { got <- platform + "|" + author + "|" + text },
		Command:   func(command, value string) { got <- "command|" + command + "|" + value },
		Connected: func() { c.NotifyState(context.Background(), map[string]any{"ldcMode": "live"}) },
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	c.Configure(Settings{Address: address, Password: "wrong"})
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(c.Status().LastError, "password") {
		if time.Now().After(deadline) {
			t.Fatalf("status = %+v", c.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}

	c.Configure(Settings{Address: address, Password: password})
	for _, want := range []string{"twitch|ana|oi", "youtube|bia|olá", "kick|caio|e aí", "command|delay.preset|Ranked game"} {
		select {
		case have := <-got:
			if have != want {
				t.Errorf("got %q, want %q", have, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for " + want)
		}
	}
	select {
	case r := <-requests:
		if r["request"] != "DoAction" || r["action"].(map[string]any)["name"] != StateAction {
			t.Errorf("state request = %v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the state was not sent")
	}
	if s := c.Status(); !s.Connected || s.Version != "1.0.0" {
		t.Errorf("status = %+v", s)
	}

	c.Configure(Settings{})
	deadline = time.Now().Add(5 * time.Second)
	for c.Status().Enabled || c.Status().Connected {
		if time.Now().After(deadline) {
			t.Fatalf("status = %+v", c.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
}
