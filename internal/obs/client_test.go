package obs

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

const (
	password  = "test-password"
	salt      = "salt"
	challenge = "challenge"
)

// fakeOBS speaks enough of obs-websocket 5. It reports every request type it
// receives and sends a scene change when told to.
func fakeOBS(t *testing.T, requests chan<- string, scene <-chan string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx := r.Context()

		_ = send(ctx, conn, opHello, map[string]any{
			"obsWebSocketVersion": "5.6.0",
			"authentication":      map[string]string{"salt": salt, "challenge": challenge},
		})
		var identify struct {
			Authentication string `json:"authentication"`
		}
		if read(ctx, conn, opIdentify, &identify) != nil {
			return
		}
		if identify.Authentication != authentication(password, salt, challenge) {
			_ = conn.Close(closeAuthFailed, "auth")
			return
		}
		_ = send(ctx, conn, opIdentified, map[string]int{"negotiatedRpcVersion": 1})

		go func() {
			for name := range scene {
				_ = send(ctx, conn, opEvent, map[string]any{"eventType": "CurrentProgramSceneChanged",
					"eventData": map[string]string{"sceneName": name}})
			}
		}()
		refused := false
		for {
			var m struct {
				Data struct {
					Type string `json:"requestType"`
				} `json:"d"`
			}
			if wsjson.Read(ctx, conn, &m) != nil {
				return
			}
			requests <- m.Data.Type
			response := map[string]any{
				"GetVersion":          map[string]any{"obsVersion": "32.0.4"},
				"GetStreamStatus":     map[string]any{"outputActive": true},
				"GetProfileParameter": map[string]any{"parameterValue": "true"},
				"GetRecordStatus":     map[string]any{"outputActive": false},
				"GetOutputList": map[string]any{"outputs": []any{
					map[string]any{"outputName": "adv_stream", "outputKind": "rtmp_output", "outputActive": true},
					map[string]any{"outputName": "adv_file_output", "outputKind": "ffmpeg_muxer", "outputActive": true},
					map[string]any{"outputName": "Second platform", "outputKind": "rtmp_output", "outputActive": true},
					map[string]any{"outputName": "idle one", "outputKind": "rtmp_output", "outputActive": false},
				}},
				"GetSceneList": map[string]any{"currentProgramSceneName": "Chat",
					"scenes": []any{map[string]string{"sceneName": "Game"}, map[string]string{"sceneName": "Chat"}}},
			}[m.Data.Type]
			// like OBS while loading, refuse one query the first time
			ok := m.Data.Type != "GetSceneList" || refused
			if !ok {
				refused, response = true, nil
			}
			_ = send(ctx, conn, opResponse, map[string]any{"requestType": m.Data.Type, "responseData": response,
				"requestStatus": map[string]any{"result": ok}})
		}
	}))
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://")
}

func waitFor(t *testing.T, c *Client, ok func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s := c.Status()
		if ok(s) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("status = %+v", s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFollowsOBSAndOnlyReads(t *testing.T) {
	requests := make(chan string, 32)
	scene := make(chan string)
	address := fakeOBS(t, requests, scene)

	scenes := make(chan string, 4)
	c := New(func(s string) { scenes <- s }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	c.Configure(Settings{Address: address, Password: "wrong"})
	st := waitFor(t, c, func(s Status) bool { return s.LastError != "" })
	if st.Connected || !strings.Contains(st.LastError, "password") {
		t.Fatalf("status = %+v", st)
	}

	c.Configure(Settings{Address: address, Password: password})
	st = waitFor(t, c, func(s Status) bool { return s.Connected && s.Streaming && s.Version != "" && s.Scene != "" })
	if st.Scene != "Chat" || strings.Join(st.Scenes, ",") != "Chat,Game" || st.Recording {
		t.Errorf("status = %+v", st)
	}
	// neither OBS's own stream, a recording nor an idle output counts
	st = waitFor(t, c, func(s Status) bool { return len(s.OtherOutputs) > 0 })
	if strings.Join(st.OtherOutputs, ",") != "Second platform" {
		t.Errorf("other outputs = %q", st.OtherOutputs)
	}

	scene <- "Game"
	select {
	case got := <-scenes:
		if got != "Game" {
			t.Errorf("scene = %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("scene change not reported")
	}

	for len(requests) > 0 {
		if r := <-requests; !strings.HasPrefix(r, "Get") {
			t.Errorf("client sent a request that is not read-only: %s", r)
		}
	}

	c.Configure(Settings{})
	waitFor(t, c, func(s Status) bool { return !s.Enabled && !s.Connected })
}
