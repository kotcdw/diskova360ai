package ws

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/diskovaai/diskovaai/internal/agent"
	"github.com/diskovaai/diskovaai/internal/session"
	"github.com/diskovaai/diskovaai/pkg/types"
	"github.com/google/uuid"
	gorilla "github.com/gorilla/websocket"
)

var upgrader = gorilla.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingInterval   = (pongWait * 9) / 10
	maxMessageSize = 1024 * 1024
)

type ClientMessage struct {
	Type    string          `json:"type"`
	Content string          `json:"content,omitempty"`
	Session string          `json:"session,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
}

type ServerMessage struct {
	Type    string      `json:"type"`
	Content string      `json:"content,omitempty"`
	Session string      `json:"session,omitempty"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

type Handler struct {
	agentMgr  *agent.Manager
	sessStore *session.Store
	clients   map[string]*ClientConn
	mu        sync.RWMutex
}

type ClientConn struct {
	id       string
	conn     *gorilla.Conn
	send     chan []byte
	handler  *Handler
	session  string
	mu       sync.Mutex
}

func NewHandler(mgr *agent.Manager, store *session.Store) *Handler {
	return &Handler{
		agentMgr:  mgr,
		sessStore: store,
		clients:   make(map[string]*ClientConn),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade: %v", err)
		return
	}

	client := &ClientConn{
		id:      uuid.New().String(),
		conn:    conn,
		send:    make(chan []byte, 256),
		handler: h,
	}

	h.mu.Lock()
	h.clients[client.id] = client
	h.mu.Unlock()

	go client.writePump()
	go client.readPump()
}

func (h *Handler) Remove(id string) {
	h.mu.Lock()
	delete(h.clients, id)
	h.mu.Unlock()
}

func (c *ClientConn) readPump() {
	defer func() {
		c.handler.Remove(c.id)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			break
		}

		var msg ClientMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			c.sendJSON(ServerMessage{Type: "error", Error: "invalid message format"})
			continue
		}

		c.handleMessage(msg)
	}
}

func (c *ClientConn) handleMessage(msg ClientMessage) {
	switch msg.Type {
	case "chat":
		c.handleChat(msg)
	case "create_session":
		c.handleCreateSession(msg)
	case "list_sessions":
		c.handleListSessions()
	case "list_agents":
		c.handleListAgents()
	case "ping":
		c.sendJSON(ServerMessage{Type: "pong"})
	default:
		c.sendJSON(ServerMessage{Type: "error", Error: "unknown message type: " + msg.Type})
	}
}

func (c *ClientConn) handleChat(msg ClientMessage) {
	if msg.Session == "" {
		c.sendJSON(ServerMessage{Type: "error", Error: "session id required"})
		return
	}

	sess, err := c.handler.sessStore.GetSession(msg.Session)
	if err != nil {
		c.sendJSON(ServerMessage{Type: "error", Error: "session not found"})
		return
	}

	agentType := types.AgentType(sess.AgentID)
	agt, ok := c.handler.agentMgr.GetAgent(agentType)
	if !ok {
		c.sendJSON(ServerMessage{Type: "error", Error: "agent not found"})
		return
	}

	eventCh := make(chan types.StreamEvent, 100)
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		defer cancel()
		agt.Run(ctx, sess, msg.Content, eventCh)
	}()

	go func() {
		defer cancel()
		for event := range eventCh {
			c.sendJSON(ServerMessage{
				Type:    string(event.Type),
				Content: event.Content,
				Session: sess.ID,
				Data:    event.Data,
				Error:   event.Error,
			})
		}
	}()
}

func (c *ClientConn) handleCreateSession(msg ClientMessage) {
	var params struct {
		AgentID  string `json:"agent_id"`
		Model    string `json:"model"`
		Provider string `json:"provider"`
		Project  string `json:"project"`
	}
	if msg.Data != nil {
		json.Unmarshal(msg.Data, &params)
	}
	if params.AgentID == "" {
		params.AgentID = string(types.AgentBuild)
	}

	sess := &types.Session{
		ID:        uuid.New().String(),
		AgentID:   params.AgentID,
		Model:     params.Model,
		Provider:  params.Provider,
		Project:   params.Project,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := c.handler.sessStore.CreateSession(sess); err != nil {
		c.sendJSON(ServerMessage{Type: "error", Error: "failed to create session"})
		return
	}

	c.session = sess.ID
	c.sendJSON(ServerMessage{Type: "session_created", Session: sess.ID, Data: sess})
}

func (c *ClientConn) handleListSessions() {
	sessions, _ := c.handler.sessStore.ListSessions(100, 0)
	c.sendJSON(ServerMessage{Type: "sessions", Data: sessions})
}

func (c *ClientConn) handleListAgents() {
	agents := c.handler.agentMgr.ListAgents()
	c.sendJSON(ServerMessage{Type: "agents", Data: agents})
}

func (c *ClientConn) sendJSON(msg interface{}) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	select {
	case c.send <- data:
	default:
		log.Printf("client %s send buffer full, dropping message", c.id)
	}
}

func (c *ClientConn) writePump() {
	ticker := time.NewTicker(pingInterval)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(gorilla.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(gorilla.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(gorilla.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
