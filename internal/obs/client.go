// Package obs follows OBS Studio through obs-websocket 5. It only reads status:
// it never asks OBS to start, stop or change anything.
package obs

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	rpcVersion = 1
	// General, Scenes and Outputs events
	subscriptions = 1 | 4 | 64

	closeAuthFailed = websocket.StatusCode(4009)

	handshakeTimeout = 10 * time.Second
	// retryDelay is how long to wait before repeating a refused query: OBS
	// refuses them while it is still loading.
	retryDelay = time.Second
	maxMessage = 4 << 20
	// outputsEvery is how often the outputs of OBS are listed: it sends no
	// event when a plugin starts one.
	outputsEvery = 5 * time.Second

	opHello      = 0
	opIdentify   = 1
	opIdentified = 2
	opEvent      = 5
	opRequest    = 6
	opResponse   = 7
)

// Settings say where OBS is. An empty Address disables the client.
type Settings struct {
	Address  string // host:port of the WebSocket server
	Password string
}

// Status is what is currently known about OBS.
type Status struct {
	Enabled   bool     `json:"enabled"`
	Connected bool     `json:"connected"`
	Version   string   `json:"version,omitempty"`
	Streaming bool     `json:"streaming"`
	Recording bool     `json:"recording"`
	Scene     string   `json:"scene,omitempty"`
	Scenes    []string `json:"scenes,omitempty"`
	// StreamDelay: the delay of OBS itself is on, which adds to this one.
	StreamDelay bool `json:"streamDelay"`
	// OtherOutputs are active streaming outputs besides the main one, such as
	// those of multistream plugins. What they send does not pass through here.
	OtherOutputs []string `json:"otherOutputs,omitempty"`
	LastError    string   `json:"lastError,omitempty"`
}

// Client keeps a connection to OBS, reconnecting as needed.
type Client struct {
	log     *slog.Logger
	onScene func(string)

	mu       sync.Mutex
	settings Settings
	status   Status
	restart  context.CancelFunc
	changed  chan struct{}
}

// New returns a client. onScene runs when the program scene changes.
func New(onScene func(string), log *slog.Logger) *Client {
	return &Client{log: log, onScene: onScene, changed: make(chan struct{}, 1)}
}

// Configure replaces the settings and reconnects.
func (c *Client) Configure(s Settings) {
	c.mu.Lock()
	c.settings = s
	c.status = Status{Enabled: s.Address != ""}
	if c.restart != nil {
		c.restart()
	}
	c.mu.Unlock()

	select {
	case c.changed <- struct{}{}:
	default:
	}
}

// Status returns a snapshot.
func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.status
	s.Scenes = slices.Clone(s.Scenes)
	s.OtherOutputs = slices.Clone(s.OtherOutputs)
	return s
}

// Run connects and follows OBS until ctx is cancelled.
func (c *Client) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		c.mu.Lock()
		settings := c.settings
		connection, cancel := context.WithCancel(ctx)
		c.restart = cancel
		c.mu.Unlock()

		wait := time.Duration(0) // wait for new settings
		if settings.Address != "" {
			connected, err := c.session(connection, settings)
			if ctx.Err() == nil && connection.Err() == nil {
				c.disconnected(err)
				if connected {
					backoff = time.Second
				}
				wait = backoff
				backoff = min(backoff*2, 15*time.Second)
			}
		}

		var timer <-chan time.Time
		if wait > 0 {
			timer = time.After(wait)
		}
		select {
		case <-ctx.Done():
		case <-c.changed:
			backoff = time.Second
		case <-timer:
		}
		cancel()
	}
}

func (c *Client) disconnected(err error) {
	message := "connection closed"
	switch {
	case websocket.CloseStatus(err) == closeAuthFailed:
		message = "OBS rejected the WebSocket password"
	case err != nil:
		message = err.Error()
	}

	c.mu.Lock()
	first := c.status.Connected || c.status.LastError != message
	c.status = Status{Enabled: true, LastError: message}
	c.mu.Unlock()
	if first {
		c.log.Warn("OBS WebSocket disconnected", "error", message)
	}
}

type envelope struct {
	Op   int             `json:"op"`
	Data json.RawMessage `json:"d"`
}

type hello struct {
	Version        string `json:"obsWebSocketVersion"`
	Authentication *struct {
		Challenge string `json:"challenge"`
		Salt      string `json:"salt"`
	} `json:"authentication"`
}

func authentication(password, salt, challenge string) string {
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return base64.StdEncoding.EncodeToString(sum[:])
	}
	return hash(hash(password+salt) + challenge)
}

func read(ctx context.Context, conn *websocket.Conn, want int, into any) error {
	var m envelope
	if err := wsjson.Read(ctx, conn, &m); err != nil {
		return err
	}
	if m.Op != want {
		return fmt.Errorf("unexpected message %d", m.Op)
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(m.Data, into)
}

func send(ctx context.Context, conn *websocket.Conn, op int, data any) error {
	return wsjson.Write(ctx, conn, map[string]any{"op": op, "d": data})
}

// session runs one connection. The first result reports whether it identified.
func (c *Client) session(ctx context.Context, s Settings) (bool, error) {
	setup, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()

	conn, _, err := websocket.Dial(setup, "ws://"+s.Address, nil)
	if err != nil {
		return false, fmt.Errorf("cannot reach OBS at %s", s.Address)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxMessage)

	var h hello
	if err := read(setup, conn, opHello, &h); err != nil {
		return false, err
	}
	identify := map[string]any{"rpcVersion": rpcVersion, "eventSubscriptions": subscriptions}
	if h.Authentication != nil {
		if s.Password == "" {
			return false, errors.New("OBS requires a WebSocket password")
		}
		identify["authentication"] = authentication(s.Password, h.Authentication.Salt, h.Authentication.Challenge)
	}
	if err := send(setup, conn, opIdentify, identify); err != nil {
		return false, err
	}
	if err := read(setup, conn, opIdentified, nil); err != nil {
		return false, err
	}

	c.update(func(st *Status) { *st = Status{Enabled: true, Connected: true} })
	c.log.Info("OBS WebSocket connected", "version", h.Version)

	query := func(request string) error {
		data := map[string]any{"requestType": request, "requestId": request}
		if request == "GetProfileParameter" {
			data["requestData"] = map[string]string{"parameterCategory": "Output", "parameterName": "DelayEnable"}
		}
		return send(ctx, conn, opRequest, data)
	}
	for _, request := range []string{"GetVersion", "GetSceneList", "GetStreamStatus", "GetRecordStatus", "GetProfileParameter", "GetOutputList"} {
		if err := query(request); err != nil {
			return true, err
		}
	}

	listing, stopListing := context.WithCancel(ctx)
	defer stopListing()
	go func() {
		ticker := time.NewTicker(outputsEvery)
		defer ticker.Stop()
		for {
			select {
			case <-listing.Done():
				return
			case <-ticker.C:
				_ = query("GetOutputList") // a failed write also fails the read below
			}
		}
	}()

	for {
		var m envelope
		if err := wsjson.Read(ctx, conn, &m); err != nil {
			return true, err
		}
		refused, err := c.handle(m)
		if err != nil {
			return true, err
		}
		// the profile or its settings may have changed before this stream
		if startedStreaming(m) {
			if err := query("GetProfileParameter"); err != nil {
				return true, err
			}
		}
		if refused != "" {
			// a failed write also fails the read above
			time.AfterFunc(retryDelay, func() { _ = query(refused) })
		}
	}
}

func (c *Client) update(f func(*Status)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f(&c.status)
}

func startedStreaming(m envelope) bool {
	var event struct {
		Type string  `json:"eventType"`
		Data payload `json:"eventData"`
	}
	return m.Op == opEvent && json.Unmarshal(m.Data, &event) == nil &&
		event.Type == "StreamStateChanged" && event.Data.OutputActive
}

type payload struct {
	OBSVersion   string `json:"obsVersion"`
	CurrentScene string `json:"currentProgramSceneName"`
	SceneName    string `json:"sceneName"`
	OutputActive bool   `json:"outputActive"`
	Value        string `json:"parameterValue"`
	Scenes       []struct {
		Name string `json:"sceneName"`
	} `json:"scenes"`
	Outputs []struct {
		Name   string `json:"outputName"`
		Kind   string `json:"outputKind"`
		Active bool   `json:"outputActive"`
	} `json:"outputs"`
}

// streamingKinds are the OBS output types that send to a server.
var streamingKinds = []string{"rtmp_output", "whip_output", "ffmpeg_mpegts_muxer", "ftl_output"}

// otherOutputs names the active streaming outputs that are not OBS's own
// "Start Streaming" one.
func (p payload) otherOutputs() []string {
	var names []string
	for _, o := range p.Outputs {
		if !o.Active || o.Name == "simple_stream" || o.Name == "adv_stream" || !slices.Contains(streamingKinds, o.Kind) {
			continue
		}
		name := []rune(o.Name)
		if len(names) < 8 {
			names = append(names, string(name[:min(len(name), 64)]))
		}
	}
	slices.Sort(names)
	return names
}

func (p payload) sceneNames() []string {
	// OBS lists scenes from the bottom of its list to the top
	names := make([]string, 0, len(p.Scenes))
	for i := len(p.Scenes) - 1; i >= 0; i-- {
		names = append(names, p.Scenes[i].Name)
	}
	return names
}

// handle applies one message. refused names a query OBS could not answer yet.
func (c *Client) handle(m envelope) (refused string, err error) {
	var message struct {
		EventType     string  `json:"eventType"`
		EventData     payload `json:"eventData"`
		RequestType   string  `json:"requestType"`
		ResponseData  payload `json:"responseData"`
		RequestStatus struct {
			Result bool `json:"result"`
		} `json:"requestStatus"`
	}
	if err := json.Unmarshal(m.Data, &message); err != nil {
		return "", fmt.Errorf("invalid message from OBS: %w", err)
	}
	if m.Op == opResponse && !message.RequestStatus.Result {
		return message.RequestType, nil
	}

	var scene string
	var appeared []string
	switch {
	case m.Op == opResponse:
		d := message.ResponseData
		c.update(func(st *Status) {
			switch message.RequestType {
			case "GetVersion":
				st.Version = d.OBSVersion
			case "GetSceneList":
				st.Scenes, st.Scene = d.sceneNames(), d.CurrentScene
			case "GetStreamStatus":
				st.Streaming = d.OutputActive
			case "GetRecordStatus":
				st.Recording = d.OutputActive
			case "GetProfileParameter":
				st.StreamDelay = d.Value == "true"
			case "GetOutputList":
				names := d.otherOutputs()
				if len(names) > 0 && !slices.Equal(names, st.OtherOutputs) {
					appeared = names
				}
				st.OtherOutputs = names
			}
		})

	case m.Op == opEvent:
		d := message.EventData
		c.update(func(st *Status) {
			switch message.EventType {
			case "CurrentProgramSceneChanged":
				if st.Scene != d.SceneName {
					st.Scene, scene = d.SceneName, d.SceneName
				}
			case "SceneListChanged":
				st.Scenes = d.sceneNames()
			case "StreamStateChanged":
				st.Streaming = d.OutputActive
			case "RecordStateChanged":
				st.Recording = d.OutputActive
			}
		})
	}

	if appeared != nil {
		c.log.Warn("OBS is sending video that bypasses the delay", "outputs", strings.Join(appeared, ", "))
	}
	if scene != "" && c.onScene != nil {
		c.onScene(scene)
	}
	return "", nil
}
