package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/diskovaai/diskovaai/internal/llm"
	"github.com/diskovaai/diskovaai/internal/permission"
	"github.com/diskovaai/diskovaai/internal/tools"
	"github.com/diskovaai/diskovaai/pkg/types"
)

type mockProvider struct {
	name      string
	responses []mockResponse
	mu        sync.Mutex
	callCount int
}

type mockResponse struct {
	events []types.StreamEvent
	err    error
	hold   bool // if true, don't close the response channel after sending events
}

func (m *mockProvider) Name() string { return m.name }

func (m *mockProvider) Chat(req types.ChatRequest) (<-chan types.StreamEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.callCount >= len(m.responses) {
		ch := make(chan types.StreamEvent, 1)
		ch <- types.StreamEvent{Type: types.EventDone}
		close(ch)
		return ch, nil
	}

	resp := m.responses[m.callCount]
	m.callCount++

	if resp.err != nil {
		return nil, resp.err
	}

	ch := make(chan types.StreamEvent, len(resp.events))
	for _, e := range resp.events {
		ch <- e
	}
	if !resp.hold {
		close(ch)
	}
	return ch, nil
}

func mockTextEvent(content string) types.StreamEvent {
	return types.StreamEvent{Type: types.EventMessage, Content: content}
}

func mockToolCallEvent(name string, args map[string]string) types.StreamEvent {
	raw, _ := json.Marshal(args)
	tc := types.ToolCall{
		ID:   "call_1",
		Type: "function",
		Function: types.ToolCallFunction{
			Name:      name,
			Arguments: raw,
		},
	}
	return types.StreamEvent{Type: types.EventToolCall, Data: tc}
}

func mockDoneEvent() types.StreamEvent {
	return types.StreamEvent{Type: types.EventDone}
}

// TestAgentSimpleChat verifies a basic text-only response (no tool calls).
func TestAgentSimpleChat(t *testing.T) {
	mock := &mockProvider{
		name: "mock",
		responses: []mockResponse{
			{events: []types.StreamEvent{
				mockTextEvent("Hello! I'm the assistant."),
				mockDoneEvent(),
			}},
		},
	}
	dir := t.TempDir()
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{"bash"}, Permissions: types.PermissionConfig{AllowBash: true}},
		},
	}
	llmReg := llm.NewRegistry(cfg)
	llmReg.Register("mock", mock)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := NewManager(llmReg, toolReg, permCheck, cfg)

	agt, ok := mgr.GetAgent(types.AgentBuild)
	if !ok {
		t.Fatal("agent not found")
	}

	sess := &types.Session{ID: "test-session", Project: dir}
	eventCh := make(chan types.StreamEvent, 10)
	ctx := context.Background()

	agt.Run(ctx, sess, "hello", eventCh)

	var events []types.StreamEvent
	for e := range eventCh {
		events = append(events, e)
	}

	if len(events) < 2 {
		t.Fatalf("expected at least 2 events (message + done), got %d", len(events))
	}
	if events[0].Type != types.EventMessage {
		t.Errorf("expected first event type message, got %s", events[0].Type)
	}
	if events[0].Content != "Hello! I'm the assistant." {
		t.Errorf("unexpected content: %s", events[0].Content)
	}
	last := events[len(events)-1]
	if last.Type != types.EventDone {
		t.Errorf("expected last event type done, got %s", last.Type)
	}
	if len(sess.Messages) != 2 {
		t.Fatalf("expected 2 messages (user + assistant), got %d", len(sess.Messages))
	}
	if sess.Messages[0].Role != types.RoleUser || sess.Messages[0].Content != "hello" {
		t.Error("first message should be user's hello")
	}
	if sess.Messages[1].Role != types.RoleAssistant {
		t.Error("second message should be assistant")
	}
}

// TestAgentToolCallThenResponse verifies a tool call followed by a response.
func TestAgentToolCallThenResponse(t *testing.T) {
	dir := t.TempDir()
	mock := &mockProvider{
		name: "mock",
		responses: []mockResponse{
			{
				events: []types.StreamEvent{
					mockToolCallEvent("bash", map[string]string{"command": "echo hello"}),
					mockDoneEvent(),
				},
			},
			{
				events: []types.StreamEvent{
					mockTextEvent("Command output was: hello"),
					mockDoneEvent(),
				},
			},
		},
	}
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{"bash"}, Permissions: types.PermissionConfig{AllowBash: true}},
		},
	}
	llmReg := llm.NewRegistry(cfg)
	llmReg.Register("mock", mock)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := NewManager(llmReg, toolReg, permCheck, cfg)

	agt, ok := mgr.GetAgent(types.AgentBuild)
	if !ok {
		t.Fatal("agent not found")
	}

	sess := &types.Session{ID: "test-session", Project: dir}
	eventCh := make(chan types.StreamEvent, 20)
	ctx := context.Background()

	agt.Run(ctx, sess, "run echo hello", eventCh)

	var events []types.StreamEvent
	for e := range eventCh {
		events = append(events, e)
	}

	hasToolResult := false
	for _, e := range events {
		if e.Type == types.EventToolResult {
			hasToolResult = true
		}
	}
	if !hasToolResult {
		t.Error("expected at least one tool result event")
	}
	if len(events) < 3 {
		t.Fatalf("expected at least 3 events, got %d", len(events))
	}
	if events[len(events)-1].Type != types.EventDone {
		t.Errorf("expected last event to be done, got %s", events[len(events)-1].Type)
	}
	if len(sess.Messages) < 3 {
		t.Fatalf("expected at least 3 messages (user+assistant+tool), got %d", len(sess.Messages))
	}
	hasToolMsg := false
	for _, m := range sess.Messages {
		if m.Role == types.RoleTool {
			hasToolMsg = true
			break
		}
	}
	if !hasToolMsg {
		t.Error("expected a tool role message in session")
	}
}

// TestAgentError verifies error from provider is forwarded.
func TestAgentError(t *testing.T) {
	dir := t.TempDir()
	mock := &mockProvider{
		name: "mock",
		responses: []mockResponse{
			{err: fmt.Errorf("API error: rate limited")},
		},
	}
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{}, Permissions: types.PermissionConfig{}},
		},
	}
	llmReg := llm.NewRegistry(cfg)
	llmReg.Register("mock", mock)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := NewManager(llmReg, toolReg, permCheck, cfg)

	agt, _ := mgr.GetAgent(types.AgentBuild)
	sess := &types.Session{ID: "test-session", Project: dir}
	eventCh := make(chan types.StreamEvent, 10)
	ctx := context.Background()

	agt.Run(ctx, sess, "hello", eventCh)

	var events []types.StreamEvent
	for e := range eventCh {
		events = append(events, e)
	}

	if len(events) == 0 {
		t.Fatal("expected at least one event")
	}
	if events[0].Type != types.EventError {
		t.Errorf("expected error event, got %s", events[0].Type)
	}
	if len(sess.Messages) != 1 {
		t.Errorf("expected only user message, got %d", len(sess.Messages))
	}
}

// TestAgentCancellation verifies context cancellation stops the agent.
func TestAgentCancellation(t *testing.T) {
	dir := t.TempDir()
	mock := &mockProvider{
		name: "mock",
		responses: []mockResponse{
			{
				events: []types.StreamEvent{
					mockTextEvent("Starting long operation..."),
				},
				hold: true, // keep channel open so agent blocks reading stream
			},
		},
	}
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{}, Permissions: types.PermissionConfig{}},
		},
	}
	llmReg := llm.NewRegistry(cfg)
	llmReg.Register("mock", mock)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := NewManager(llmReg, toolReg, permCheck, cfg)

	agt, _ := mgr.GetAgent(types.AgentBuild)
	sess := &types.Session{ID: "test-session", Project: dir}
	eventCh := make(chan types.StreamEvent, 10)
	ctx, cancel := context.WithCancel(context.Background())

	go agt.Run(ctx, sess, "do something slow", eventCh)

	time.Sleep(50 * time.Millisecond)
	cancel()

	var events []types.StreamEvent
	for e := range eventCh {
		events = append(events, e)
	}

	gotCancel := false
	for _, e := range events {
		if e.Type == types.EventError && e.Error == "cancelled" {
			gotCancel = true
			break
		}
	}
	if !gotCancel {
		t.Error("expected cancellation error event")
	}
}

// TestAgentPermissionDenied verifies tool call is blocked by permissions.
func TestAgentPermissionDenied(t *testing.T) {
	dir := t.TempDir()
	mock := &mockProvider{
		name: "mock",
		responses: []mockResponse{
			{
				events: []types.StreamEvent{
					mockToolCallEvent("bash", map[string]string{"command": "whoami"}),
					mockDoneEvent(),
				},
			},
			{
				events: []types.StreamEvent{
					mockTextEvent("The permission was denied."),
					mockDoneEvent(),
				},
			},
		},
	}
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{"bash"}, Permissions: types.PermissionConfig{AllowBash: false}},
		},
	}
	llmReg := llm.NewRegistry(cfg)
	llmReg.Register("mock", mock)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := NewManager(llmReg, toolReg, permCheck, cfg)

	agt, _ := mgr.GetAgent(types.AgentBuild)
	sess := &types.Session{ID: "test-session", Project: dir}
	eventCh := make(chan types.StreamEvent, 20)
	ctx := context.Background()

	agt.Run(ctx, sess, "run a command", eventCh)

	var events []types.StreamEvent
	for e := range eventCh {
		events = append(events, e)
	}

	hasToolResult := false
	for _, e := range events {
		if e.Type == types.EventToolResult {
			hasToolResult = true
			if result, ok := e.Data.(types.ToolResult); ok {
				if result.Success {
					t.Error("expected tool result to indicate failure")
				}
				if result.Error == "" {
					t.Error("expected error message in tool result")
				}
			}
			break
		}
	}
	if !hasToolResult {
		t.Error("expected tool result event (even for permission denied)")
	}
}

// TestAgentMultipleToolCalls verifies handling multiple tool calls in one response.
func TestAgentMultipleToolCalls(t *testing.T) {
	dir := t.TempDir()
	mock := &mockProvider{
		name: "mock",
		responses: []mockResponse{
			{
				events: []types.StreamEvent{
					mockTextEvent("Let me check both files."),
					mockToolCallEvent("read", map[string]string{"path": "foo.txt"}),
					mockToolCallEvent("read", map[string]string{"path": "bar.txt"}),
					mockDoneEvent(),
				},
			},
			{
				events: []types.StreamEvent{
					mockTextEvent("Both files checked."),
					mockDoneEvent(),
				},
			},
		},
	}
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{"read", "bash"}, Permissions: types.PermissionConfig{AllowBash: true}},
		},
	}
	llmReg := llm.NewRegistry(cfg)
	llmReg.Register("mock", mock)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := NewManager(llmReg, toolReg, permCheck, cfg)

	agt, _ := mgr.GetAgent(types.AgentBuild)
	sess := &types.Session{ID: "test-session", Project: dir}
	eventCh := make(chan types.StreamEvent, 30)
	ctx := context.Background()

	agt.Run(ctx, sess, "check both files", eventCh)

	var events []types.StreamEvent
	for e := range eventCh {
		events = append(events, e)
	}

	toolResultCount := 0
	for _, e := range events {
		if e.Type == types.EventToolResult {
			toolResultCount++
		}
	}
	if toolResultCount < 2 {
		t.Errorf("expected at least 2 tool result events, got %d", toolResultCount)
	}
	if events[len(events)-1].Type != types.EventDone {
		t.Errorf("expected final done event, got %s", events[len(events)-1].Type)
	}
}

// TestAgentUnknownToolCall verifies graceful handling of unknown tool.
func TestAgentUnknownToolCall(t *testing.T) {
	dir := t.TempDir()
	mock := &mockProvider{
		name: "mock",
		responses: []mockResponse{
			{
				events: []types.StreamEvent{
					mockToolCallEvent("nonexistent_tool", map[string]string{}),
					mockDoneEvent(),
				},
			},
			{
				events: []types.StreamEvent{
					mockTextEvent("That tool doesn't exist."),
					mockDoneEvent(),
				},
			},
		},
	}
	cfg := &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{ID: types.AgentBuild, Name: "build", Model: "test-model", Provider: "mock",
				Tools: []string{"bash"}, Permissions: types.PermissionConfig{AllowBash: true}},
		},
	}
	llmReg := llm.NewRegistry(cfg)
	llmReg.Register("mock", mock)
	toolReg := tools.NewRegistry(dir)
	permCheck := permission.NewChecker(cfg.Agents)
	mgr := NewManager(llmReg, toolReg, permCheck, cfg)

	agt, _ := mgr.GetAgent(types.AgentBuild)
	sess := &types.Session{ID: "test-session", Project: dir}
	eventCh := make(chan types.StreamEvent, 20)
	ctx := context.Background()

	agt.Run(ctx, sess, "use weird tool", eventCh)

	var events []types.StreamEvent
	for e := range eventCh {
		events = append(events, e)
	}

	hasToolResult := false
	for _, e := range events {
		if e.Type == types.EventToolResult {
			hasToolResult = true
			if result, ok := e.Data.(types.ToolResult); ok {
				if result.Success {
					t.Error("expected tool result to indicate failure for unknown tool")
				}
			}
			break
		}
	}
	if !hasToolResult {
		t.Error("expected tool result event for unknown tool")
	}
}
