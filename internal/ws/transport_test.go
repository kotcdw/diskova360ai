package ws

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/diskovaai/diskovaai/internal/agent"
	"github.com/diskovaai/diskovaai/internal/llm"
	"github.com/diskovaai/diskovaai/internal/permission"
	"github.com/diskovaai/diskovaai/internal/session"
	"github.com/diskovaai/diskovaai/internal/tools"
	"github.com/diskovaai/diskovaai/pkg/types"
	gorilla "github.com/gorilla/websocket"
)

func newTestHandler(t *testing.T) (*Handler, *session.Store, func()) {
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{}, Permissions: types.PermissionConfig{}},
		},
	}
	dir := t.TempDir()
	llmReg := llm.NewRegistry(cfg)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := agent.NewManager(llmReg, toolReg, permCheck, cfg)

	store, err := session.NewStore(dir + "/test.db")
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	h := NewHandler(mgr, store)
	return h, store, func() { store.Close() }
}

func TestWebSocketUpgrade(t *testing.T) {
	h, _, cleanup := newTestHandler(t)
	defer cleanup()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Use a basic upgrade to avoid gorilla's origin check
		upgrader.CheckOrigin = func(r *http.Request) bool { return true }
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := gorilla.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("websocket dial failed: %v", err)
	}
	defer conn.Close()

	msg := ClientMessage{Type: "ping"}
	data, _ := json.Marshal(msg)
	if err := conn.WriteMessage(gorilla.TextMessage, data); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	_, resp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	var srvMsg ServerMessage
	if err := json.Unmarshal(resp, &srvMsg); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if srvMsg.Type != "pong" {
		t.Errorf("expected pong, got %s", srvMsg.Type)
	}
}

func TestWebSocketUnknownMessage(t *testing.T) {
	h, _, cleanup := newTestHandler(t)
	defer cleanup()

	srv := httptest.NewServer(http.HandlerFunc(h.ServeHTTP))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := gorilla.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	msg := ClientMessage{Type: "unknown_type"}
	data, _ := json.Marshal(msg)
	conn.WriteMessage(gorilla.TextMessage, data)

	_, resp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	var srvMsg ServerMessage
	json.Unmarshal(resp, &srvMsg)
	if srvMsg.Type != "error" {
		t.Errorf("expected error, got %s", srvMsg.Type)
	}
}

func TestWebSocketCreateSession(t *testing.T) {
	h, _, cleanup := newTestHandler(t)
	defer cleanup()

	srv := httptest.NewServer(http.HandlerFunc(h.ServeHTTP))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := gorilla.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	create := ClientMessage{
		Type: "create_session",
		Data: json.RawMessage(`{"agent_id":"build"}`),
	}
	data, _ := json.Marshal(create)
	conn.WriteMessage(gorilla.TextMessage, data)

	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, resp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	var srvMsg ServerMessage
	json.Unmarshal(resp, &srvMsg)
	if srvMsg.Type != "session_created" {
		t.Errorf("expected session_created, got %s", srvMsg.Type)
	}
	if srvMsg.Session == "" {
		t.Error("expected non-empty session id")
	}
}

func TestWebSocketListAgents(t *testing.T) {
	h, _, cleanup := newTestHandler(t)
	defer cleanup()

	srv := httptest.NewServer(http.HandlerFunc(h.ServeHTTP))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := gorilla.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	msg := ClientMessage{Type: "list_agents"}
	data, _ := json.Marshal(msg)
	conn.WriteMessage(gorilla.TextMessage, data)

	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, resp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	var srvMsg ServerMessage
	json.Unmarshal(resp, &srvMsg)
	if srvMsg.Type != "agents" {
		t.Errorf("expected agents, got %s", srvMsg.Type)
	}
}
