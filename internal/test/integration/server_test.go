package integration

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diskovaai/diskovaai/internal/agent"
	"github.com/diskovaai/diskovaai/internal/llm"
	"github.com/diskovaai/diskovaai/internal/permission"
	"github.com/diskovaai/diskovaai/internal/server"
	"github.com/diskovaai/diskovaai/internal/session"
	"github.com/diskovaai/diskovaai/internal/tools"
	"github.com/diskovaai/diskovaai/pkg/types"
	gorilla "github.com/gorilla/websocket"
)

// mockLLM returns a fixed response for testing
type mockLLM struct {
	name string
}

func (m *mockLLM) Name() string { return m.name }

func (m *mockLLM) Chat(req types.ChatRequest) (<-chan types.StreamEvent, error) {
	ch := make(chan types.StreamEvent, 3)
	ch <- types.StreamEvent{Type: types.EventMessage, Content: "Hello from " + m.name + "!"}
	ch <- types.StreamEvent{Type: types.EventDone}
	close(ch)
	return ch, nil
}

func newTestServer(t *testing.T) (http.Handler, func()) {
	t.Helper()
	dir := t.TempDir()
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{}, Permissions: types.PermissionConfig{}},
			{ID: types.AgentPlan, Name: "plan", Model: "test-model", Provider: "mock",
				Tools: []string{}, Permissions: types.PermissionConfig{}},
		},
		Server: types.ServerConfig{Host: "localhost", Port: 0},
	}
	llmReg := llm.NewRegistry(cfg)
	llmReg.Register("mock", &mockLLM{name: "mock"})
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := agent.NewManager(llmReg, toolReg, permCheck, cfg)

	store, err := session.NewStore(dir + "/e2e.db")
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	s := server.New(&cfg.Server, mgr, store)
	return s.StartRouter(), func() { store.Close() }
}

func request(method, path string, body interface{}) *http.Request {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func statusOK(code int) bool {
	return code == http.StatusOK || code == http.StatusCreated
}

// --- E2E HTTP Tests ---

func TestE2EHealth(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	req := request("GET", "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp map[string]string
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp["status"] != "ok" {
		t.Errorf("expected status=ok, got %s", resp["status"])
	}
}

func TestE2ESessionLifecycle(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	// Create session
	createBody := map[string]string{"agent_id": "build", "model": "gpt-4o", "provider": "openai"}
	req := request("POST", "/sessions", createBody)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if !statusOK(rec.Code) {
		t.Fatalf("create session: expected 200/201, got %d: %s", rec.Code, rec.Body.String())
	}

	var created types.Session
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" {
		t.Fatal("expected non-empty session ID")
	}
	if created.AgentID != "build" {
		t.Errorf("expected agent_id=build, got %s", created.AgentID)
	}

	// List sessions
	req = request("GET", "/sessions", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var sessions []*types.Session
	json.NewDecoder(rec.Body).Decode(&sessions)
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}

	// Get session
	req = request("GET", "/sessions/"+created.ID, nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if !statusOK(rec.Code) {
		t.Fatalf("get session: expected 200, got %d", rec.Code)
	}

	var fetched types.Session
	json.NewDecoder(rec.Body).Decode(&fetched)
	if fetched.ID != created.ID {
		t.Errorf("expected session ID %s, got %s", created.ID, fetched.ID)
	}

	// Delete session
	req = request("DELETE", "/sessions/"+created.ID, nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent && rec.Code != http.StatusOK {
		t.Errorf("delete: expected 200/204, got %d", rec.Code)
	}

	// Verify deleted
	req = request("GET", "/sessions/"+created.ID, nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("get deleted session: expected 404, got %d", rec.Code)
	}
}

func TestE2EMultipleSessions(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	// Create 3 sessions
	ids := make([]string, 3)
	for i := 0; i < 3; i++ {
		body := map[string]string{"agent_id": "build"}
		req := request("POST", "/sessions", body)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if !statusOK(rec.Code) {
			t.Fatalf("create session %d: got %d", i, rec.Code)
		}
		var s types.Session
		json.NewDecoder(rec.Body).Decode(&s)
		ids[i] = s.ID
	}

	// List should return 3
	req := request("GET", "/sessions", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var sessions []*types.Session
	json.NewDecoder(rec.Body).Decode(&sessions)
	if len(sessions) != 3 {
		t.Fatalf("expected 3 sessions, got %d", len(sessions))
	}

	// Delete middle session
	req = request("DELETE", "/sessions/"+ids[1], nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent && rec.Code != http.StatusOK {
		t.Errorf("delete middle: expected 200/204, got %d", rec.Code)
	}

	// List should return 2
	req = request("GET", "/sessions", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	sessions = nil
	json.NewDecoder(rec.Body).Decode(&sessions)
	if len(sessions) != 2 {
		t.Fatalf("expected 2 sessions after delete, got %d", len(sessions))
	}
}

func TestE2EAgents(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	req := request("GET", "/agents", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var agents []types.AgentConfig
	json.NewDecoder(rec.Body).Decode(&agents)
	if len(agents) == 0 {
		t.Fatal("expected at least 1 agent")
	}

	hasBuild := false
	hasPlan := false
	for _, a := range agents {
		if a.ID == types.AgentBuild {
			hasBuild = true
		}
		if a.ID == types.AgentPlan {
			hasPlan = true
		}
	}
	if !hasBuild {
		t.Error("expected build agent in list")
	}
	if !hasPlan {
		t.Error("expected plan agent in list")
	}
}

func TestE2EChat(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	// Create session first
	body := map[string]string{"agent_id": "build"}
	req := request("POST", "/sessions", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var sess types.Session
	json.NewDecoder(rec.Body).Decode(&sess)

	// Send chat message
	chatBody := map[string]string{"message": "hello"}
	req = request("POST", "/sessions/"+sess.ID+"/chat", chatBody)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("chat: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Should be SSE stream
	ct := rec.Header().Get("Content-Type")
	if ct != "text/event-stream" {
		t.Errorf("expected content-type text/event-stream, got %s", ct)
	}

	// Parse SSE events
	scanner := bufio.NewScanner(rec.Body)
	eventsFound := 0
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") {
			eventsFound++
		}
	}
	if eventsFound == 0 {
		t.Error("expected at least 1 SSE event")
	}
}

func TestE2EChatInvalidSession(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	body := map[string]string{"message": "hello"}
	req := request("POST", "/sessions/nonexistent/chat", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for unknown session, got %d", rec.Code)
	}
}

func TestE2ETokensEndpoint(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	req := request("GET", "/tokens", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp map[string]float64
	json.NewDecoder(rec.Body).Decode(&resp)
	if _, ok := resp["total_cost"]; !ok {
		t.Error("expected total_cost in response")
	}
}

func TestE2EConcurrentSessions(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	var wg sync.WaitGroup
	errCh := make(chan error, 10)

	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			body := map[string]string{"agent_id": "build"}
			req := request("POST", "/sessions", body)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if !statusOK(rec.Code) {
				errCh <- nil // signal failure
				return
			}
			var sess types.Session
			json.NewDecoder(rec.Body).Decode(&sess)
			if sess.ID == "" {
				errCh <- nil
			}
		}(i)
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			t.Fatal("concurrent session creation failed")
		}
	}

	// Verify all 5 created
	req := request("GET", "/sessions", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var sessions []*types.Session
	json.NewDecoder(rec.Body).Decode(&sessions)
	if len(sessions) != 5 {
		t.Errorf("expected 5 sessions from concurrent creates, got %d", len(sessions))
	}
}

// --- E2E WebSocket Tests ---

func wsURL(srv *httptest.Server) string {
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
}

func TestE2EWebSocketPingPong(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	srv := httptest.NewServer(router)
	defer srv.Close()

	conn, _, err := gorilla.DefaultDialer.Dial(wsURL(srv), nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	msg := map[string]string{"type": "ping"}
	data, _ := json.Marshal(msg)
	if err := conn.WriteMessage(gorilla.TextMessage, data); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	_, resp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	var srvMsg struct {
		Type string `json:"type"`
	}
	json.Unmarshal(resp, &srvMsg)
	if srvMsg.Type != "pong" {
		t.Errorf("expected pong, got %s", srvMsg.Type)
	}
}

func TestE2EWebSocketCreateSession(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	srv := httptest.NewServer(router)
	defer srv.Close()

	conn, _, err := gorilla.DefaultDialer.Dial(wsURL(srv), nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	create := map[string]interface{}{
		"type": "create_session",
		"data": map[string]string{"agent_id": "build"},
	}
	data, _ := json.Marshal(create)
	conn.WriteMessage(gorilla.TextMessage, data)

	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, resp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	var srvMsg struct {
		Type    string `json:"type"`
		Session string `json:"session"`
	}
	json.Unmarshal(resp, &srvMsg)
	if srvMsg.Type != "session_created" {
		t.Errorf("expected session_created, got %s", srvMsg.Type)
	}
	if srvMsg.Session == "" {
		t.Error("expected non-empty session id")
	}
}

func TestE2EWebSocketListAgents(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	srv := httptest.NewServer(router)
	defer srv.Close()

	conn, _, err := gorilla.DefaultDialer.Dial(wsURL(srv), nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	msg := map[string]string{"type": "list_agents"}
	data, _ := json.Marshal(msg)
	conn.WriteMessage(gorilla.TextMessage, data)

	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, resp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	var srvMsg struct {
		Type string `json:"type"`
	}
	json.Unmarshal(resp, &srvMsg)
	if srvMsg.Type != "agents" {
		t.Errorf("expected agents, got %s", srvMsg.Type)
	}
}

func TestE2EWebSocketChatRoundtrip(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	srv := httptest.NewServer(router)
	defer srv.Close()

	conn, _, err := gorilla.DefaultDialer.Dial(wsURL(srv), nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	// Create session via WebSocket
	create := map[string]interface{}{
		"type": "create_session",
		"data": map[string]string{"agent_id": "build"},
	}
	data, _ := json.Marshal(create)
	conn.WriteMessage(gorilla.TextMessage, data)

	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, resp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read session_created failed: %v", err)
	}
	var createResp struct {
		Type    string `json:"type"`
		Session string `json:"session"`
	}
	json.Unmarshal(resp, &createResp)

	// Send chat message via WebSocket
	chat := map[string]string{
		"type":    "chat",
		"session": createResp.Session,
		"content": "hello from E2E",
	}
	data, _ = json.Marshal(chat)
	conn.WriteMessage(gorilla.TextMessage, data)

	// Read streaming response
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	foundResponse := false
	for {
		_, resp, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var srvMsg struct {
			Type    string `json:"type"`
			Content string `json:"content"`
			Done    bool   `json:"done"`
		}
		json.Unmarshal(resp, &srvMsg)
		if srvMsg.Type == "message" && srvMsg.Content != "" {
			foundResponse = true
		}
		if srvMsg.Done {
			break
		}
	}
	if !foundResponse {
		t.Error("expected at least one chat response message")
	}
}

func TestE2EWebSocketUnknownType(t *testing.T) {
	router, cleanup := newTestServer(t)
	defer cleanup()

	srv := httptest.NewServer(router)
	defer srv.Close()

	conn, _, err := gorilla.DefaultDialer.Dial(wsURL(srv), nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	msg := map[string]string{"type": "bogus_type"}
	data, _ := json.Marshal(msg)
	conn.WriteMessage(gorilla.TextMessage, data)

	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, resp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	var srvMsg struct {
		Type string `json:"type"`
	}
	json.Unmarshal(resp, &srvMsg)
	if srvMsg.Type != "error" {
		t.Errorf("expected error type, got %s", srvMsg.Type)
	}
}
