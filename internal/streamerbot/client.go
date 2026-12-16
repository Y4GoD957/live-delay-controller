// Package streamerbot connects to the WebSocket server of Streamer.bot, on this
// computer. From it the application receives the chat of the accounts the user
// already signed in there and the names of actions that ran, and it tells
// Streamer.bot when its own state changes. It follows the documented protocol
// (docs.streamer.bot/api/websocket).
package streamerbot

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	handshakeTimeout = 10 * time.Second
	maxMessage       = 1 << 20
	// StateAction is the Streamer.bot action run, when the user created it, each
	// time the state changes.
	StateAction = "LDC state"
	// ActionPrefix marks the actions whose name is a command for the application.
	ActionPrefix = "LDC "
)

// Settings say where Streamer.bot is. An empty Address disables the client.
type Settings struct {
	Address  string // host:port, on this computer
	Password string
}

// Status is what is known about the connection.
type Status struct {
	Enabled   bool   `json:"enabled"`
	Connected bool   `json:"connected"`
	Version   string `json:"version,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

// Handlers receive what arrives. They must not block.
type Handlers struct {
	Chat func(platform, author, text string)
	// Command is an action named "LDC <command> [value]" that ran.
	Command func(command, value string)
	// Connected runs after each successful connection.
	Connected func()
}

// Client keeps a connection to Streamer.bot, reconnecting as needed.
type Client struct {
	log      *slog.Logger
	handlers Handlers

	mu       sync.Mutex
	settings Settings
	status   Status
	restart  context.CancelFunc
	conn     *websocket.Conn
	changed  chan struct{}
}

// New returns a client that is off until configured.
func New(handlers Handlers, log *slog.Logger) *Client {
	return &Client{handlers: handlers, log: log, changed: make(chan struct{}, 1)}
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
	return c.status
}

// Run connects and follows Streamer.bot until ctx is cancelled.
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
	if err != nil {
		message = err.Error()
	}
	c.mu.Lock()
	first := c.status.Connected || c.status.LastError != message
	c.status = Status{Enabled: true, LastError: message}
	c.conn = nil
	c.mu.Unlock()
	if first {
		c.log.Warn("Streamer.bot disconnected", "error", message)
	}
}

// NotifyState runs the state action with these arguments. It does nothing while
// disconnected, and Streamer.bot ignores it when no action has that name.
func (c *Client) NotifyState(ctx context.Context, args map[string]any) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	// a failed write also fails the read of the session
	_ = wsjson.Write(ctx, conn, map[string]any{"request": "DoAction", "id": "state",
		"action": map[string]string{"name": StateAction}, "args": args})
}

// authentication is the answer to the challenge of the Hello message.
func authentication(password, salt, challenge string) string {
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return base64.StdEncoding.EncodeToString(sum[:])
	}
	return hash(hash(password+salt) + challenge)
}

type message struct {
	Request        string `json:"request"`
	ID             string `json:"id"`
	Status         string `json:"status"`
	Authentication *struct {
		Salt      string `json:"salt"`
		Challenge string `json:"challenge"`
	} `json:"authentication"`
	Info struct {
		Version string `json:"version"`
	} `json:"info"`
	Event struct {
		Source string `json:"source"`
		Type   string `json:"type"`
	} `json:"event"`
	Data json.RawMessage `json:"data"`
}

// session runs one connection. The first result reports whether it subscribed.
func (c *Client) session(ctx context.Context, s Settings) (bool, error) {
	setup, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()

	conn, _, err := websocket.Dial(setup, "ws://"+s.Address+"/", nil)
	if err != nil {
		return false, fmt.Errorf("cannot reach Streamer.bot at %s: is its WebSocket Server started?", s.Address)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxMessage)

	// answer reads until the reply to the request with this id
	answer := func(id string) (message, error) {
		for {
			var m message
			if err := wsjson.Read(setup, conn, &m); err != nil {
				return m, err
			}
			if m.ID == id {
				return m, nil
			}
		}
	}

	var hello message
	if err := wsjson.Read(setup, conn, &hello); err != nil {
		return false, err
	}
	if hello.Request != "Hello" {
		return false, errors.New("this is not a Streamer.bot WebSocket server")
	}
	if a := hello.Authentication; a != nil {
		if s.Password == "" {
			return false, errors.New("a WebSocket password is required by Streamer.bot")
		}
		if err := wsjson.Write(setup, conn, map[string]any{"request": "Authenticate", "id": "auth",
			"authentication": authentication(s.Password, a.Salt, a.Challenge)}); err != nil {
			return false, err
		}
		m, err := answer("auth")
		if err != nil || m.Status != "ok" {
			return false, errors.New("the WebSocket password was rejected by Streamer.bot")
		}
	}
	if err := wsjson.Write(setup, conn, map[string]any{"request": "Subscribe", "id": "subscribe", "events": map[string][]string{
		"Twitch": {"ChatMessage"}, "YouTube": {"Message"}, "Kick": {"ChatMessage"}, "Raw": {"Action"},
	}}); err != nil {
		return false, err
	}
	m, err := answer("subscribe")
	if err != nil {
		return false, err
	}
	if m.Status != "ok" {
		return false, errors.New("the event subscription was refused by Streamer.bot")
	}

	c.mu.Lock()
	c.status = Status{Enabled: true, Connected: true, Version: hello.Info.Version}
	c.conn = conn
	c.mu.Unlock()
	c.log.Info("Streamer.bot connected", "version", hello.Info.Version)
	if c.handlers.Connected != nil {
		c.handlers.Connected()
	}

	for {
		var m message
		if err := wsjson.Read(ctx, conn, &m); err != nil {
			return true, err
		}
		c.handle(m)
	}
}

func (c *Client) handle(m message) {
	if m.Event.Source == "" {
		return
	}
	var data struct {
		Name string `json:"name"` // of the action
		User struct {
			Name string `json:"name"`
		} `json:"user"`
		Text    string          `json:"text"`
		Message json.RawMessage `json:"message"`
	}
	// a field of another shape in one event must not end the connection
	_ = json.Unmarshal(m.Data, &data)

	switch m.Event.Source + "." + m.Event.Type {
	case "Twitch.ChatMessage", "Kick.ChatMessage", "YouTube.Message":
		text := data.Text
		if m.Event.Source == "YouTube" {
			_ = json.Unmarshal(data.Message, &text)
		}
		if data.User.Name != "" && text != "" && c.handlers.Chat != nil {
			c.handlers.Chat(strings.ToLower(m.Event.Source), data.User.Name, text)
		}
	case "Raw.Action":
		name := strings.TrimSpace(data.Name)
		if len(name) <= len(ActionPrefix) || !strings.EqualFold(name[:len(ActionPrefix)], ActionPrefix) ||
			strings.EqualFold(name, StateAction) || c.handlers.Command == nil {
			return
		}
		command, value, _ := strings.Cut(strings.TrimSpace(name[len(ActionPrefix):]), " ")
		c.handlers.Command(command, strings.TrimSpace(value))
	}
}
