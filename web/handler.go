package web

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
	"github.com/diskovaai/diskovaai/internal/session"
	"github.com/diskovaai/diskovaai/internal/token"
	"github.com/diskovaai/diskovaai/pkg/types"
	"github.com/google/uuid"
)

type Server struct {
	agentMgr *agent.Manager
	sessions *session.Store
	tokens   *token.Counter
	mu       sync.Mutex
}

func New(mgr *agent.Manager, store *session.Store) *Server {
	return &Server{agentMgr: mgr, sessions: store, tokens: token.NewCounter()}
}

func (s *Server) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/sessions", s.handleSessions)
	mux.HandleFunc("/api/sessions/", s.handleSessionByID)
	mux.HandleFunc("/api/agents", s.handleAgents)
	mux.HandleFunc("/api/tokens", s.handleTokens)
	mux.HandleFunc("/api/chat", s.handleChat)
	return mux
}

var idxTmpl = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>DiskovaAI</title>
<link rel="stylesheet" href="https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.11.1/styles/catppuccin-mocha.min.css">
<script src="https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.11.1/highlight.min.js"></script>
<style>
* { margin: 0; padding: 0; box-sizing: border-box; }
body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif; background: #1e1e2e; color: #cdd6f4; height: 100vh; display: flex; }
.sidebar { width: 280px; background: #181825; border-right: 1px solid #313244; display: flex; flex-direction: column; }
.sidebar h2 { padding: 16px; font-size: 14px; text-transform: uppercase; color: #6c7086; letter-spacing: 1px; border-bottom: 1px solid #313244; }
.session-list { flex: 1; overflow-y: auto; }
.session-item { padding: 12px 16px; cursor: pointer; border-bottom: 1px solid #1e1e2e; font-size: 13px; }
.session-item:hover { background: #313244; }
.session-item.active { background: #45475a; }
.session-item .date { font-size: 11px; color: #6c7086; margin-top: 4px; }
.main { flex: 1; display: flex; flex-direction: column; }
.chat-header { padding: 16px 20px; border-bottom: 1px solid #313244; display: flex; align-items: center; gap: 12px; }
.chat-header select { background: #313244; color: #cdd6f4; border: 1px solid #45475a; padding: 6px 12px; border-radius: 6px; font-size: 13px; }
.chat-header button { background: #45475a; color: #cdd6f4; border: none; padding: 6px 12px; border-radius: 6px; cursor: pointer; font-size: 13px; }
.chat-header button:hover { background: #585b70; }
.messages { flex: 1; overflow-y: auto; padding: 20px; }
.message { margin-bottom: 16px; max-width: 80%; }
.message.user { margin-left: auto; }
.message .label { font-size: 11px; font-weight: 600; text-transform: uppercase; color: #6c7086; margin-bottom: 4px; }
.message .bubble { padding: 10px 14px; border-radius: 8px; font-size: 14px; line-height: 1.5; white-space: pre-wrap; }
.message.user .bubble { background: #45475a; }
.message.assistant .bubble { background: #313244; }
.message.system .bubble { background: #1e1e2e; border: 1px solid #313244; color: #a6adc8; font-size: 12px; }
.message.tool .bubble { background: #1e1e2e; border: 1px solid #f9e2af; color: #f9e2af; font-size: 12px; }
.message.error .bubble { background: #1e1e2e; border: 1px solid #f38ba8; color: #f38ba8; }
.message .bubble pre { background: #11111b; border-radius: 6px; padding: 12px; overflow-x: auto; margin: 8px 0; }
.message .bubble pre code { font-family: 'Fira Code', 'Cascadia Code', 'JetBrains Mono', monospace; font-size: 13px; line-height: 1.4; }
.message .bubble code:not(pre code) { background: #45475a; padding: 2px 6px; border-radius: 4px; font-size: 13px; }
.input-area { padding: 16px 20px; border-top: 1px solid #313244; display: flex; gap: 8px; }
.input-area textarea { flex: 1; background: #313244; color: #cdd6f4; border: 1px solid #45475a; border-radius: 8px; padding: 10px 14px; font-size: 14px; resize: none; font-family: inherit; min-height: 44px; }
.input-area textarea:focus { outline: none; border-color: #89b4fa; }
.input-area button { background: #89b4fa; color: #1e1e2e; border: none; border-radius: 8px; padding: 10px 20px; font-size: 14px; font-weight: 600; cursor: pointer; align-self: flex-end; }
.input-area button:hover { background: #74c7ec; }
.tool-result { font-size: 12px; color: #a6adc8; padding: 8px; background: #11111b; border-radius: 4px; margin-top: 4px; }
.status-bar { padding: 8px 16px; background: #11111b; border-top: 1px solid #313244; font-size: 12px; color: #6c7086; display: flex; gap: 16px; }
</style>
</head>
<body>
<div class="sidebar">
  <h2>Sessions</h2>
  <div class="session-list" id="sessionList"></div>
</div>
<div class="main">
  <div class="chat-header">
    <select id="agentSelect"></select>
    <select id="modelSelect"></select>
    <button onclick="newSession()">+ New</button>
    <button onclick="newSession()">Clear</button>
    <button onclick="deleteSession()" style="margin-left:auto;background:#f38ba8;color:#1e1e2e">Delete</button>
  </div>
  <div class="messages" id="messages"></div>
  <div class="input-area">
    <textarea id="input" rows="2" placeholder="Type a message..." onkeydown="if(event.key==='Enter'&&!event.shiftKey){event.preventDefault();send()}"></textarea>
    <button onclick="send()">Send</button>
  </div>
  <div class="status-bar">
    <span id="statusAgent">build</span>
    <span id="statusModel">gemma4</span>
    <span id="statusTokens">tokens: --</span>
    <span id="statusCost">cost: $0.00</span>
  </div>
</div>
<script>
let currentSessionId = "";
let agents = [];
let streaming = false;
let assistantEl = null;

async function init() {
  const res = await fetch("/api/agents");
  agents = await res.json();
  const agentSel = document.getElementById("agentSelect");
  const modelSel = document.getElementById("modelSelect");
  const models = new Set();
  agentSel.innerHTML = agents.map(a => {
    models.add(a.model);
    return '<option value="'+a.id+'">'+a.name+'</option>';
  }).join("");
  modelSel.innerHTML = Array.from(models).map(m => '<option>'+m+'</option>').join("");
  agentSel.onchange = () => { updateStatusBar(); };
  modelSel.onchange = () => { updateStatusBar(); };
  loadSessions();
  newSession();
  updateTokens();
  setInterval(updateTokens, 5000);
}
function updateStatusBar() {
  const id = document.getElementById("agentSelect").value;
  const a = agents.find(function(x){return x.id===id;});
  document.getElementById("statusAgent").textContent = a ? a.name : id;
  document.getElementById("statusModel").textContent = document.getElementById("modelSelect").value;
}
async function loadSessions() {
  const res = await fetch("/api/sessions");
  const sessions = await res.json();
  const list = document.getElementById("sessionList");
  list.innerHTML = sessions.map(function(s) {
    var active = s.id==currentSessionId ? ' active' : '';
    return '<div class="session-item'+active+'" onclick="switchSession(\''+s.id+'\')"><strong>'+escapeHtml(s.agent_id||'?')+'</strong><div class="date">'+new Date(s.created_at).toLocaleString()+'</div></div>';
  }).join("");
  updateTokens();
}
async function newSession() {
  if (streaming) return;
  currentSessionId = "";
  document.getElementById("messages").innerHTML = "";
  assistantEl = null;
  updateStatusBar();
  const sel = document.getElementById("agentSelect");
  const res = await fetch("/api/sessions", { method:"POST", headers:{"Content-Type":"application/json"},
    body:JSON.stringify({agent_id:sel.value, model:document.getElementById("modelSelect").value, project:"."}) });
  const sess = await res.json();
  currentSessionId = sess.id;
  loadSessions();
}
async function switchSession(id) {
  if (streaming) return;
  currentSessionId = id;
  const res = await fetch("/api/sessions/"+id);
  const sess = await res.json();
  const msgs = document.getElementById("messages");
  msgs.innerHTML = "";
  for (const m of sess.messages || []) {
    addMessage(m.role, m.content);
  }
  loadSessions();
}
async function deleteSession() {
  if (!currentSessionId || streaming) return;
  if (!confirm("Delete this session?")) return;
  await fetch("/api/sessions/"+currentSessionId, { method:"DELETE" });
  newSession();
}
async function send() {
  if (streaming) return;
  const input = document.getElementById("input");
  const text = input.value.trim();
  if (!text || !currentSessionId) return;
  input.value = "";
  addMessage("user", text);
  streaming = true;
  assistantEl = null;
  document.getElementById("statusAgent").textContent = document.getElementById("agentSelect").value + " ⟳";
  try {
    const res = await fetch("/api/chat", { method:"POST", headers:{"Content-Type":"application/json"},
      body:JSON.stringify({session_id:currentSessionId, message:text, agent_id:document.getElementById("agentSelect").value}) });
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buf = "";
    while (true) {
      const {done, value} = await reader.read();
      if (done) break;
      buf += decoder.decode(value, {stream: true});
      const parts = buf.split("\n");
      buf = parts.pop() || "";
      for (const p of parts) {
        if (p.startsWith("data: ")) {
          try { handleSSE(JSON.parse(p.slice(6))); } catch(e) {}
        }
      }
    }
  } catch(e) { addMessage("error", e.message); }
  streaming = false;
  assistantEl = null;
  loadSessions();
}
function handleSSE(data) {
  switch (data.type) {
    case "token":
      if (!assistantEl) {
        assistantEl = addMessage("assistant", "");
      }
      const bubble = assistantEl.querySelector(".bubble");
      bubble.textContent += data.content;
      assistantEl.scrollIntoView({behavior: "smooth"});
      break;
    case "tool":
      addMessage("tool", "Tool: " + escapeHtml(data.name||data.content||""));
      break;
    case "tool_result":
      addMessage("system", "Tool result: " + escapeHtml(data.content||""));
      break;
    case "error":
      addMessage("error", data.content);
      break;
    case "done":
      document.getElementById("statusAgent").textContent = document.getElementById("agentSelect").value;
      break;
  }
}
function addMessage(role, content) {
  const msgs = document.getElementById("messages");
  const div = document.createElement("div");
  div.className = "message "+role;
  let label = role.charAt(0).toUpperCase()+role.slice(1);
  div.innerHTML = '<div class="label">'+label+'</div><div class="bubble">'+formatContent(content)+'</div>';
  msgs.appendChild(div);
  msgs.scrollTop = msgs.scrollHeight;
  highlightBlocks();
  return div;
}
function formatContent(s) {
  s = escapeHtml(s);
  var codeRE = new RegExp('\\x60\\x60\\x60(\\w*)\\n([\\s\\S]*?)\\x60\\x60\\x60', 'g');
  s = s.replace(codeRE, '<pre><code class="language-$1">$2</code></pre>');
  var inlineRE = new RegExp('\\x60([^\\x60]+)\\x60', 'g');
  s = s.replace(inlineRE, '<code>$1</code>');
  return s.replace(/\n/g, "<br>");
}
function highlightBlocks() {
  document.querySelectorAll("pre code").forEach(b => {
    try { hljs.highlightElement(b); } catch(e) {}
  });
}
async function updateTokens() {
  try {
    const url = currentSessionId ? "/api/tokens?session_id="+currentSessionId : "/api/tokens";
    const res = await fetch(url);
    if (res.ok) {
      const data = await res.json();
      document.getElementById("statusCost").textContent = "$"+(data.total_cost||0).toFixed(4);
      document.getElementById("statusTokens").textContent = "in:"+(data.input_tokens||0)+" out:"+(data.output_tokens||0)+" tok";
    }
  } catch(e) {}
}
function escapeHtml(s) {
  return s.replace(/&/g,"&amp;").replace(/</g,"&lt;").replace(/>/g,"&gt;");
}
init();
</script>
</body>
</html>`

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	fmt.Fprint(w, idxTmpl)
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case "GET":
		sessions, err := s.sessions.ListSessions(100, 0)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(sessions)
	case "POST":
		var req struct {
			AgentID  string `json:"agent_id"`
			Model    string `json:"model"`
			Provider string `json:"provider"`
			Project  string `json:"project"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if req.AgentID == "" {
			req.AgentID = "build"
		}
		sess := &types.Session{
			ID:        uuid.New().String(),
			AgentID:   req.AgentID,
			Model:     req.Model,
			Provider:  req.Provider,
			Project:   req.Project,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		s.sessions.CreateSession(sess)
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(sess)
	}
}

func (s *Server) handleSessionByID(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/sessions/"), "/")
	id := parts[0]
	if id == "" {
		http.Error(w, "missing id", 400)
		return
	}
	switch r.Method {
	case "GET":
		sess, err := s.sessions.GetSession(id)
		if err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		json.NewEncoder(w).Encode(sess)
	case "DELETE":
		s.sessions.DeleteSession(id)
		w.WriteHeader(204)
	default:
		http.Error(w, "method not allowed", 405)
	}
}

func (s *Server) handleTokens(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	sessionID := r.URL.Query().Get("session_id")
	var resp map[string]interface{}
	if sessionID != "" {
		usage := s.tokens.GetUsage(sessionID)
		if usage != nil {
			resp = map[string]interface{}{
				"total_cost":    usage.Cost,
				"input_tokens":  usage.InputTokens,
				"output_tokens": usage.OutputTokens,
				"model":         usage.Model,
			}
		} else {
			resp = map[string]interface{}{"total_cost": 0, "input_tokens": 0, "output_tokens": 0}
		}
	} else {
		resp = map[string]interface{}{
			"total_cost": s.tokens.TotalCost(),
		}
	}
	json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	agents := s.agentMgr.ListAgents()
	json.NewEncoder(w).Encode(agents)
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"session_id"`
		Message   string `json:"message"`
		AgentID   string `json:"agent_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, 400)
		return
	}
	sess, err := s.sessions.GetSession(req.SessionID)
	if err != nil {
		http.Error(w, `{"error":"session not found"}`, 404)
		return
	}
	agentType := types.AgentType(sess.AgentID)
	if req.AgentID != "" {
		agentType = types.AgentType(req.AgentID)
	}
	agt, ok := s.agentMgr.GetAgent(agentType)
	if !ok {
		http.Error(w, `{"error":"agent not found"}`, 400)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, `{"error":"streaming not supported"}`, 500)
		return
	}

	eventCh := make(chan types.StreamEvent, 100)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go agt.Run(ctx, sess, req.Message, eventCh)

	var fullContent string
	for event := range eventCh {
		switch event.Type {
		case types.EventMessage:
			fullContent += event.Content
			data, _ := json.Marshal(map[string]string{"type": "token", "content": event.Content})
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case types.EventToolCall:
			data, _ := json.Marshal(map[string]interface{}{"type": "tool", "name": event.Data})
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case types.EventToolResult:
			truncated := event.Content
			if len(truncated) > 300 {
				truncated = truncated[:300] + "..."
			}
			data, _ := json.Marshal(map[string]string{"type": "tool_result", "content": truncated})
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case types.EventError:
			data, _ := json.Marshal(map[string]string{"type": "error", "content": event.Error})
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}

	done, _ := json.Marshal(map[string]string{"type": "done", "content": fullContent})
	fmt.Fprintf(w, "data: %s\n\n", done)
	flusher.Flush()

	msg := types.Message{
		ID:        fmt.Sprintf("msg-%d", time.Now().UnixNano()),
		Role:      types.RoleAssistant,
		Content:   fullContent,
		CreatedAt: time.Now(),
	}
	s.sessions.AddMessage(req.SessionID, &msg)

	s.tokens.TrackInput(req.SessionID, sess.Model, token.EstimateTokens(req.Message))
	s.tokens.TrackOutput(req.SessionID, sess.Model, token.EstimateTokens(fullContent))
}

func ServeWebUI(mgr *agent.Manager, store *session.Store) error {
	s := New(mgr, store)
	addr := ":4100"
	log.Printf("Web UI starting on http://localhost%s", addr)
	return http.ListenAndServe(addr, s.Router())
}
