package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

type Event struct {
	Type  string
	Audio []byte
	Tool  *ToolCall
	Text  string
	Err   error
}

const (
	EventAudio = "audio"
	EventTool  = "tool"
	EventText  = "text"
	EventDone  = "done"
	EventError = "error"
)

type Tool struct {
	Name        string
	Description string
	Parameters  any
}

type Client interface {
	Connect(ctx context.Context) error
	SendAudio(ctx context.Context, pcm []byte) error
	Commit(ctx context.Context) error
	SendToolResult(ctx context.Context, id string, result any) error
	Events() <-chan Event
	Close() error
}

type Config struct {
	WSURL       string
	Model       string
	System      string
	Tools       []Tool
	DialTimeout time.Duration
}

func ConfigFromEnv() Config {
	ws := getenv("NABAZTAG_AI_WS_URL", "ws://127.0.0.1:8080/v1/realtime")
	if u, err := url.Parse(ws); err == nil && u.Scheme == "http" {
		u.Scheme = "ws"
		ws = u.String()
	}
	return Config{
		WSURL:       ws,
		Model:       getenv("NABAZTAG_AI_MODEL", "local"),
		System:      getenv("NABAZTAG_AI_SYSTEM", ""),
		DialTimeout: 10 * time.Second,
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type wireMessage struct {
	Type      string          `json:"type"`
	Model     string          `json:"model,omitempty"`
	System    string          `json:"system,omitempty"`
	Data      string          `json:"data,omitempty"`
	Tools     []Tool          `json:"tools,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	Result    any             `json:"result,omitempty"`
	Message   string          `json:"message,omitempty"`
}

type LocalWSClient struct {
	cfg  Config
	conn *websocket.Conn

	mu     sync.Mutex
	events chan Event
	done   chan struct{}
	once   sync.Once
}

func NewLocalWSClient(cfg Config) *LocalWSClient {
	cfg.Tools = append(cfg.Tools, defaultTools()...)
	return &LocalWSClient{
		cfg:    cfg,
		events: make(chan Event, 64),
		done:   make(chan struct{}),
	}
}

func defaultTools() []Tool {
	return []Tool{
		{
			Name:        "move_ears",
			Description: "Déplace les oreilles du lapin (0 = baissées, 16 = levées) pour exprimer une émotion.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"left":  map[string]any{"type": "integer", "minimum": 0, "maximum": 16},
					"right": map[string]any{"type": "integer", "minimum": 0, "maximum": 16},
				},
				"required": []string{"left", "right"},
			},
		},
		{
			Name:        "set_leds",
			Description: "Change la couleur des LEDs du lapin (nom de couleur ou composantes RGB) et le pattern.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"color":   map[string]any{"type": "string"},
					"pattern": map[string]any{"type": "string", "enum": []string{"solid", "pulse", "blink", "off"}},
				},
				"required": []string{"color"},
			},
		},
	}
}

func (c *LocalWSClient) Connect(ctx context.Context) error {
	d := websocket.Dialer{HandshakeTimeout: c.cfg.DialTimeout}
	conn, _, err := d.DialContext(ctx, c.cfg.WSURL, nil)
	if err != nil {
		return fmt.Errorf("dial %s: %w", c.cfg.WSURL, err)
	}
	c.conn = conn
	if err := c.send(wireMessage{
		Type:   "session",
		Model:  c.cfg.Model,
		System: c.cfg.System,
		Tools:  c.cfg.Tools,
	}); err != nil {
		conn.Close()
		return fmt.Errorf("send session: %w", err)
	}
	go c.readLoop()
	return nil
}

func (c *LocalWSClient) send(m wireMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	return c.conn.WriteJSON(m)
}

func (c *LocalWSClient) SendAudio(ctx context.Context, pcm []byte) error {
	return c.send(wireMessage{
		Type: "audio",
		Data: base64.StdEncoding.EncodeToString(pcm),
	})
}

func (c *LocalWSClient) Commit(ctx context.Context) error {
	return c.send(wireMessage{Type: "commit"})
}

func (c *LocalWSClient) SendToolResult(ctx context.Context, id string, result any) error {
	return c.send(wireMessage{Type: "tool_result", ID: id, Result: result})
}

func (c *LocalWSClient) readLoop() {
	for {
		var m wireMessage
		if err := c.conn.ReadJSON(&m); err != nil {
			select {
			case <-c.done:
				return
			default:
			}
			c.emit(Event{Type: EventError, Err: fmt.Errorf("ws read: %w", err)})
			return
		}
		switch m.Type {
		case EventAudio:
			raw, err := base64.StdEncoding.DecodeString(m.Data)
			if err != nil {
				c.emit(Event{Type: EventError, Err: fmt.Errorf("decode audio: %w", err)})
				continue
			}
			c.emit(Event{Type: EventAudio, Audio: raw})
		case EventTool:
			c.emit(Event{Type: EventTool, Tool: &ToolCall{ID: m.ID, Name: m.Name, Arguments: m.Arguments}})
		case EventText:
			c.emit(Event{Type: EventText, Text: m.Data})
		case EventDone:
			c.emit(Event{Type: EventDone})
			return
		default:
			c.emit(Event{Type: EventText, Text: m.Message})
		}
	}
}

func (c *LocalWSClient) emit(e Event) {
	select {
	case c.events <- e:
	case <-c.done:
	}
}

func (c *LocalWSClient) Events() <-chan Event { return c.events }

func (c *LocalWSClient) Close() error {
	c.once.Do(func() { close(c.done) })
	if c.conn != nil {
		_ = c.conn.WriteJSON(wireMessage{Type: "bye"})
		return c.conn.Close()
	}
	return nil
}
