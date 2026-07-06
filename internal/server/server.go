package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/diskovaai/diskovaai/internal/agent"
	"github.com/diskovaai/diskovaai/internal/auth"
	"github.com/diskovaai/diskovaai/internal/auth/oauth"
	"github.com/diskovaai/diskovaai/internal/session"
	"github.com/diskovaai/diskovaai/internal/ws"
	"github.com/diskovaai/diskovaai/pkg/types"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type Server struct {
	cfg          *types.ServerConfig
	agents       *agent.Manager
	session      *session.Store
	auth         *auth.Authenticator
	oauthMgr     *oauth.Manager
	gitMgr       interface{}
	skillsMgr    interface{}
	tokenCounter interface{}
	wsHandler    *ws.Handler
	server       *http.Server
	mu           sync.Mutex
}

func New(cfg *types.ServerConfig, mgr *agent.Manager, store *session.Store) *Server {
	om := oauth.NewManager()
	om.Register(oauth.NewGitHubProvider())
	om.Register(oauth.NewOpenAIProvider())
	return &Server{
		cfg:       cfg,
		agents:    mgr,
		session:   store,
		auth:      auth.New(cfg.Auth),
		oauthMgr: om,
		wsHandler: ws.NewHandler(mgr, store),
	}
}

func NewFromComponents(mgr *agent.Manager, store *session.Store, cfg *types.ServerConfig, gm interface{}, sm interface{}, tc interface{}) *Server {
	om := oauth.NewManager()
	om.Register(oauth.NewGitHubProvider())
	om.Register(oauth.NewOpenAIProvider())
	return &Server{
		cfg:          cfg,
		agents:       mgr,
		session:      store,
		auth:         auth.New(cfg.Auth),
		oauthMgr:     om,
		gitMgr:       gm,
		skillsMgr:    sm,
		tokenCounter: tc,
		wsHandler:    ws.NewHandler(mgr, store),
	}
}

func (s *Server) StartRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware)
	if s.auth != nil {
		r.Use(s.auth.Middleware)
	}

	r.Get("/health", s.handleHealth)
	r.Post("/sessions", s.handleCreateSession)
	r.Get("/sessions", s.handleListSessions)
	r.Get("/sessions/{id}", s.handleGetSession)
	r.Delete("/sessions/{id}", s.handleDeleteSession)
	r.Post("/sessions/{id}/chat", s.handleChat)
	r.Post("/sessions/{id}/undo", s.handleUndo)
	r.Post("/sessions/{id}/redo", s.handleRedo)
	r.Get("/sessions/{id}/tokens", s.handleTokenUsage)
	r.Get("/agents", s.handleListAgents)
	r.Get("/tokens", s.handleTotalTokens)
	r.Get("/ws", s.wsHandler.ServeHTTP)

	r.Route("/auth", func(r chi.Router) {
		r.Get("/providers", s.handleOAuthProviders)
		r.Post("/{provider}/login", s.handleOAuthLogin)
		r.Post("/{provider}/poll", s.handleOAuthPoll)
	})

	return r
}

func (s *Server) Start() error {
	r := s.StartRouter()
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	s.server = &http.Server{
		Addr:    addr,
		Handler: r,
	}
	log.Printf("DiskovaAI server starting on %s", addr)
	return s.server.ListenAndServe()
}

func (s *Server) Stop() error {
	if s.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.server.Shutdown(ctx)
	}
	return nil
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func userFromRequest(r *http.Request) string {
	return auth.GetUser(r.Context()).UserID
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AgentID  string `json:"agent_id"`
		Model    string `json:"model"`
		Provider string `json:"provider"`
		Project  string `json:"project"`
	}
	json.NewDecoder(r.Body).Decode(&req)

	if req.AgentID == "" {
		req.AgentID = string(types.AgentBuild)
	}
	if req.Provider == "" {
		req.Provider = "openai"
	}

	sess := &types.Session{
		ID:        uuid.New().String(),
		AgentID:   req.AgentID,
		Model:     req.Model,
		Provider:  req.Provider,
		Project:   req.Project,
		UserID:    userFromRequest(r),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Messages:  []types.Message{},
	}

	if err := s.session.CreateSession(sess); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(sess)
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	uid := userFromRequest(r)
	sessions, err := s.session.ListSessionsByUser(uid, 50, 0)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(sessions)
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	sess, err := s.session.GetSession(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if sess.UserID != "" && sess.UserID != userFromRequest(r) {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	json.NewEncoder(w).Encode(sess)
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	sess, err := s.session.GetSession(id)
	if err != nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	if sess.UserID != "" && sess.UserID != userFromRequest(r) {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	if err := s.session.DeleteSession(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	sess, err := s.session.GetSession(id)
	if err != nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	if sess.UserID != "" && sess.UserID != userFromRequest(r) {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	var req struct {
		Message  string `json:"message"`
		AgentID  string `json:"agent_id,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	agentType := types.AgentType(sess.AgentID)
	if req.AgentID != "" {
		agentType = types.AgentType(req.AgentID)
	}

	agt, ok := s.agents.GetAgent(agentType)
	if !ok {
		http.Error(w, fmt.Sprintf("agent not found: %s", agentType), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	eventCh := make(chan types.StreamEvent, 100)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go agt.Run(ctx, sess, req.Message, eventCh)

	for event := range eventCh {
		data, _ := json.Marshal(event)
		fmt.Fprintf(w, "data: %s\n\n", data)
		flusher.Flush()
	}

	if err := s.session.AddMessage(id, &sess.Messages[len(sess.Messages)-1]); err != nil {
		log.Printf("error saving message: %v", err)
	}
}

func (s *Server) handleListAgents(w http.ResponseWriter, r *http.Request) {
	agents := s.agents.ListAgents()
	json.NewEncoder(w).Encode(agents)
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	if gm, ok := s.gitMgr.(interface{ Undo() (string, error) }); ok {
		msg, err := gm.Undo()
		if err != nil {
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": msg})
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"message": "git not available"})
}

func (s *Server) handleRedo(w http.ResponseWriter, r *http.Request) {
	if gm, ok := s.gitMgr.(interface{ Redo() (string, error) }); ok {
		msg, err := gm.Redo()
		if err != nil {
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": msg})
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"message": "git not available"})
}

func (s *Server) handleTokenUsage(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if tc, ok := s.tokenCounter.(interface{ FormatUsage(string) string }); ok {
		result := tc.FormatUsage(id)
		json.NewEncoder(w).Encode(map[string]string{"usage": result})
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"usage": "token counter not available"})
}

func (s *Server) handleTotalTokens(w http.ResponseWriter, r *http.Request) {
	if tc, ok := s.tokenCounter.(interface{ TotalCost() float64 }); ok {
		cost := tc.TotalCost()
		json.NewEncoder(w).Encode(map[string]float64{"total_cost": cost})
		return
	}
	json.NewEncoder(w).Encode(map[string]float64{"total_cost": 0})
}

func (s *Server) handleOAuthProviders(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(s.oauthMgr.ToJSON())
}

func (s *Server) handleOAuthLogin(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	p, ok := s.oauthMgr.Get(provider)
	if !ok {
		http.Error(w, `{"error":"unknown provider"}`, http.StatusBadRequest)
		return
	}

	dcr, err := p.StartDeviceFlow(r.Context())
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(dcr)
}

func (s *Server) handleOAuthPoll(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	p, ok := s.oauthMgr.Get(provider)
	if !ok {
		http.Error(w, `{"error":"unknown provider"}`, http.StatusBadRequest)
		return
	}

	var req struct {
		DeviceCode string `json:"device_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}

	if req.DeviceCode == "" {
		http.Error(w, `{"error":"device_code required"}`, http.StatusBadRequest)
		return
	}

	token, err := p.PollToken(r.Context(), req.DeviceCode)
	if err != nil {
		errStr := err.Error()
		if isOAuthPending(errStr) {
			json.NewEncoder(w).Encode(map[string]string{"status": "pending", "error": errStr})
			return
		}
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, errStr), http.StatusBadRequest)
		return
	}

	if token.UserID != "" && s.auth.Enabled() {
		s.auth.AddKey(token.AccessToken, token.UserID)
	}

	json.NewEncoder(w).Encode(token)
}

func isOAuthPending(err string) bool {
	pendings := []string{"authorization_pending", "slow_down", "access_denied"}
	for _, p := range pendings {
		if strings.Contains(err, p) {
			return true
		}
	}
	return false
}
