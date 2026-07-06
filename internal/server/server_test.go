package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diskovaai/diskovaai/internal/agent"
	"github.com/diskovaai/diskovaai/internal/auth/oauth"
	"github.com/diskovaai/diskovaai/internal/llm"
	"github.com/diskovaai/diskovaai/internal/permission"
	"github.com/diskovaai/diskovaai/internal/session"
	"github.com/diskovaai/diskovaai/internal/tools"
	"github.com/diskovaai/diskovaai/pkg/types"
)

func newTestServer(t *testing.T) (*Server, func()) {
	dir := t.TempDir()
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{}, Permissions: types.PermissionConfig{}},
		},
		Server: types.ServerConfig{Host: "localhost", Port: 0},
	}
	llmReg := llm.NewRegistry(cfg)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := agent.NewManager(llmReg, toolReg, permCheck, cfg)

	store, err := session.NewStore(dir + "/test.db")
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	om := oauth.NewManager()
	om.Register(oauth.NewGitHubProvider())
	om.Register(oauth.NewOpenAIProvider())

	s := &Server{
		cfg:      &cfg.Server,
		agents:   mgr,
		session:  store,
		oauthMgr: om,
	}
	return s, func() { store.Close() }
}

func statusOK(code int) bool {
	return code == http.StatusOK || code == http.StatusCreated
}

type mockLLM struct{}

func (m *mockLLM) Name() string { return "mock" }
func (m *mockLLM) Chat(req types.ChatRequest) (<-chan types.StreamEvent, error) {
	ch := make(chan types.StreamEvent, 2)
	ch <- types.StreamEvent{Type: types.EventMessage, Content: "mock response"}
	ch <- types.StreamEvent{Type: types.EventDone}
	close(ch)
	return ch, nil
}

func newServerRouter(t *testing.T) (http.Handler, func()) {
	dir := t.TempDir()
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{}, Permissions: types.PermissionConfig{}},
		},
		Server: types.ServerConfig{Host: "localhost", Port: 0},
	}
	llmReg := llm.NewRegistry(cfg)
	llmReg.Register("mock", &mockLLM{})
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := agent.NewManager(llmReg, toolReg, permCheck, cfg)

	store, err := session.NewStore(dir + "/test.db")
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	s := New(&cfg.Server, mgr, store)
	return s.StartRouter(), func() { store.Close() }
}

func newRequest(method, path string, body interface{}) *http.Request {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestHealthEndpoint(t *testing.T) {
	s, cleanup := newTestServer(t)
	defer cleanup()

	req := newRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()
	s.handleHealth(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var resp map[string]string
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp["status"] != "ok" {
		t.Errorf("expected ok, got %s", resp["status"])
	}
}

func TestCreateAndGetSessionViaRouter(t *testing.T) {
	router, cleanup := newServerRouter(t)
	defer cleanup()

	body := map[string]string{"agent_id": "build", "model": "gpt-4", "provider": "openai"}
	req := newRequest("POST", "/sessions", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if !statusOK(rec.Code) {
		t.Fatalf("expected 200/201, got %d: %s", rec.Code, rec.Body.String())
	}

	var created types.Session
	json.NewDecoder(rec.Body).Decode(&created)
	if created.ID == "" {
		t.Fatal("expected session ID")
	}

	req2 := newRequest("GET", "/sessions/"+created.ID, nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if !statusOK(rec2.Code) {
		t.Errorf("expected 200/201, got %d: %s", rec2.Code, rec2.Body.String())
	}
}

func TestListSessions(t *testing.T) {
	router, cleanup := newServerRouter(t)
	defer cleanup()

	for i := 0; i < 2; i++ {
		body := map[string]string{"agent_id": "build"}
		req := newRequest("POST", "/sessions", body)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if !statusOK(rec.Code) {
			t.Fatalf("failed to create session: %d", rec.Code)
		}
	}

	req := newRequest("GET", "/sessions", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var sessions []*types.Session
	json.NewDecoder(rec.Body).Decode(&sessions)
	if len(sessions) != 2 {
		t.Errorf("expected 2 sessions, got %d", len(sessions))
	}
}

func TestDeleteSession(t *testing.T) {
	router, cleanup := newServerRouter(t)
	defer cleanup()

	body := map[string]string{"agent_id": "build"}
	req := newRequest("POST", "/sessions", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var created types.Session
	json.NewDecoder(rec.Body).Decode(&created)

	req2 := newRequest("DELETE", "/sessions/"+created.ID, nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	if !statusOK(rec2.Code) && rec2.Code != http.StatusNoContent {
		t.Errorf("expected 200/204, got %d", rec2.Code)
	}

	// Verify deleted
	req3 := newRequest("GET", "/sessions/"+created.ID, nil)
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNotFound {
		t.Errorf("expected 404 after delete, got %d", rec3.Code)
	}
}

func TestListAgents(t *testing.T) {
	router, cleanup := newServerRouter(t)
	defer cleanup()

	req := newRequest("GET", "/agents", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var agents []types.AgentConfig
	json.NewDecoder(rec.Body).Decode(&agents)
	if len(agents) == 0 {
		t.Errorf("expected at least 1 agent")
	}
}

func TestOAuthProviders(t *testing.T) {
	s, cleanup := newTestServer(t)
	defer cleanup()

	req := newRequest("GET", "/auth/providers", nil)
	rec := httptest.NewRecorder()
	s.handleOAuthProviders(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var providers []map[string]string
	json.NewDecoder(rec.Body).Decode(&providers)
	if len(providers) == 0 {
		t.Errorf("expected at least 1 provider")
	}
}

func TestOAuthLoginInvalidProvider(t *testing.T) {
	s, cleanup := newTestServer(t)
	defer cleanup()

	req := newRequest("POST", "/auth/bad/login", nil)
	rec := httptest.NewRecorder()
	s.handleOAuthLogin(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unknown provider, got %d", rec.Code)
	}
}

func TestOAuthPollMissingCode(t *testing.T) {
	s, cleanup := newTestServer(t)
	defer cleanup()

	req := newRequest("POST", "/auth/github-copilot/poll", map[string]string{})
	rec := httptest.NewRecorder()
	s.handleOAuthPoll(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing device_code, got %d", rec.Code)
	}
}

func TestTokenUsageHandlers(t *testing.T) {
	s, cleanup := newTestServer(t)
	defer cleanup()

	req := newRequest("GET", "/tokens", nil)
	rec := httptest.NewRecorder()
	s.handleTotalTokens(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestHealthConcurrent(t *testing.T) {
	s, cleanup := newTestServer(t)
	defer cleanup()

	for i := 0; i < 10; i++ {
		req := newRequest("GET", "/health", nil)
		rec := httptest.NewRecorder()
		s.handleHealth(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("iteration %d: expected 200, got %d", i, rec.Code)
		}
	}
}

func TestUserSessionIsolation(t *testing.T) {
	dir := t.TempDir()
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "openai",
				Tools: []string{}, Permissions: types.PermissionConfig{}},
		},
		Server: types.ServerConfig{Host: "localhost", Port: 0,
			Auth: types.AuthConfig{Enabled: true, APIKeys: map[string]string{
				"key-alice": "alice",
				"key-bob":   "bob",
			}},
		},
	}
	llmReg := llm.NewRegistry(cfg)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := agent.NewManager(llmReg, toolReg, permCheck, cfg)
	store, err := session.NewStore(dir + "/test.db")
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()
	s := New(&cfg.Server, mgr, store)
	router := s.StartRouter()

	reqWithKey := func(method, path string, body interface{}, apiKey string) *http.Request {
		req := newRequest(method, path, body)
		req.Header.Set("Authorization", "Bearer "+apiKey)
		return req
	}

	// Alice creates a session
	body := map[string]string{"agent_id": "build"}
	req := reqWithKey("POST", "/sessions", body, "key-alice")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if !statusOK(rec.Code) {
		t.Fatalf("alice create: expected 200/201, got %d", rec.Code)
	}
	var aliceSess types.Session
	json.NewDecoder(rec.Body).Decode(&aliceSess)
	if aliceSess.UserID != "alice" {
		t.Errorf("expected alice user_id, got %q", aliceSess.UserID)
	}

	// Alice lists sessions — should see 1
	req = reqWithKey("GET", "/sessions", nil, "key-alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var sessions []*types.Session
	json.NewDecoder(rec.Body).Decode(&sessions)
	if len(sessions) != 1 {
		t.Errorf("alice list: expected 1 session, got %d", len(sessions))
	}

	// Bob lists sessions — should see 0
	req = reqWithKey("GET", "/sessions", nil, "key-bob")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	sessions = nil
	json.NewDecoder(rec.Body).Decode(&sessions)
	if len(sessions) != 0 {
		t.Errorf("bob list: expected 0 sessions, got %d", len(sessions))
	}

	// Bob tries to get Alice's session — should get 404
	req = reqWithKey("GET", "/sessions/"+aliceSess.ID, nil, "key-bob")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("bob get alice's session: expected 404, got %d", rec.Code)
	}

	// Bob tries to delete Alice's session — should get 404
	req = reqWithKey("DELETE", "/sessions/"+aliceSess.ID, nil, "key-bob")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("bob delete alice's session: expected 404, got %d", rec.Code)
	}

	// Bob can create and access his own session
	body = map[string]string{"agent_id": "build"}
	req = reqWithKey("POST", "/sessions", body, "key-bob")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if !statusOK(rec.Code) {
		t.Fatalf("bob create: expected 200/201, got %d", rec.Code)
	}
	var bobSess types.Session
	json.NewDecoder(rec.Body).Decode(&bobSess)

	req = reqWithKey("GET", "/sessions/"+bobSess.ID, nil, "key-bob")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if !statusOK(rec.Code) {
		t.Errorf("bob get own session: expected 200, got %d", rec.Code)
	}

	// Alice still sees only her own session
	req = reqWithKey("GET", "/sessions", nil, "key-alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	sessions = nil
	json.NewDecoder(rec.Body).Decode(&sessions)
	if len(sessions) != 1 {
		t.Errorf("alice list after bob create: expected 1 session, got %d", len(sessions))
	}
}
