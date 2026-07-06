package anthropic

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestAnthropicName(t *testing.T) {
	p := New(types.AnthropicConfig{})
	if got := p.Name(); got != "anthropic" {
		t.Errorf("expected anthropic, got %s", got)
	}
}

func TestAnthropicChatNonStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("expected x-api-key header")
		}
		if r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("expected anthropic-version header")
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"content": []map[string]interface{}{
				{"type": "text", "text": "Hello from Claude"},
			},
			"stop_reason": "end_turn",
		})
	}))
	defer srv.Close()

	p := New(types.AnthropicConfig{APIKey: "test-key", BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "claude-3", Stream: false})
	if err != nil {
		t.Fatal(err)
	}

	var content string
	for evt := range ch {
		if evt.Type == types.EventMessage {
			content += evt.Content
		}
	}
	if content != "Hello from Claude" {
		t.Errorf("expected 'Hello from Claude', got %q", content)
	}
}

func TestAnthropicChatStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hello\"}}\n\n"))
		w.Write([]byte("data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\" world\"}}\n\n"))
		w.Write([]byte("data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n"))
	}))
	defer srv.Close()

	p := New(types.AnthropicConfig{APIKey: "test-key", BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "claude-3", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var content string
	for evt := range ch {
		if evt.Type == types.EventMessage {
			content += evt.Content
		}
	}
	if content != "Hello world" {
		t.Errorf("expected 'Hello world', got %q", content)
	}
}

func TestAnthropicChatToolCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"content": []map[string]interface{}{
				{"type": "text", "text": "I will search"},
				{"type": "tool_use", "id": "tu1", "name": "search", "input": map[string]interface{}{"q": "test"}},
			},
			"stop_reason": "tool_use",
		})
	}))
	defer srv.Close()

	p := New(types.AnthropicConfig{APIKey: "test-key", BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "claude-3", Stream: false})
	if err != nil {
		t.Fatal(err)
	}

	var text string
	var toolCall types.ToolCall
	for evt := range ch {
		switch evt.Type {
		case types.EventMessage:
			text += evt.Content
		case types.EventToolCall:
			toolCall = evt.Data.(types.ToolCall)
		}
	}
	if text != "I will search" {
		t.Errorf("expected 'I will search', got %q", text)
	}
	if toolCall.Function.Name != "search" {
		t.Errorf("expected search, got %s", toolCall.Function.Name)
	}
}

func TestAnthropicError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":{"message":"invalid API key"}}`))
	}))
	defer srv.Close()

	p := New(types.AnthropicConfig{APIKey: "bad-key", BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "claude-3", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var errMsg string
	for evt := range ch {
		if evt.Type == types.EventError {
			errMsg = evt.Error
		}
	}
	if errMsg == "" {
		t.Fatal("expected error")
	}
}

func TestAnthropicStreamingToolCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"tool_use\",\"id\":\"tu1\",\"name\":\"search\",\"input\":{}}}\n\n"))
		w.Write([]byte("data: {\"type\":\"content_block_stop\"}\n\n"))
		w.Write([]byte("data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"}}\n\n"))
	}))
	defer srv.Close()

	p := New(types.AnthropicConfig{APIKey: "test-key", BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "claude-3", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var toolCall types.ToolCall
	for evt := range ch {
		if evt.Type == types.EventToolCall {
			toolCall = evt.Data.(types.ToolCall)
		}
	}
	if toolCall.Function.Name != "search" {
		t.Errorf("expected search, got %s", toolCall.Function.Name)
	}
}

func TestAnthropicBuildPayload(t *testing.T) {
	p := New(types.AnthropicConfig{})
	req := types.ChatRequest{
		Model:    "claude-3",
		System:   "be concise",
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
			{Role: types.RoleAssistant, Content: "hi", ToolCalls: []types.ToolCall{
				{ID: "tc1", Type: "function", Function: types.ToolCallFunction{Name: "read", Arguments: json.RawMessage(`{}`)}},
			}},
			{Role: types.RoleTool, Content: "result", ToolID: "tc1"},
		},
		Tools: []types.ToolDefinition{
			{Name: "read"},
		},
	}
	payload := p.buildPayload(req)

	if payload["model"] != "claude-3" {
		t.Errorf("expected claude-3, got %v", payload["model"])
	}
	if payload["system"] != "be concise" {
		t.Errorf("expected system message")
	}
	messages := payload["messages"].([]map[string]interface{})
	if len(messages) != 3 {
		t.Errorf("expected 3 messages, got %d", len(messages))
	}

	content := messages[1]["content"].([]map[string]interface{})
	toolUseFound := false
	for _, block := range content {
		if block["type"] == "tool_use" {
			toolUseFound = true
		}
	}
	if !toolUseFound {
		t.Error("expected tool_use block in assistant message")
	}

	lastContent := messages[2]["content"].([]map[string]interface{})
	if lastContent[0]["type"] != "tool_result" {
		t.Errorf("expected tool_result block in tool message")
	}
}

func TestAnthropicStreamingError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"type\":\"error\",\"error\":{\"message\":\"overloaded\"}}\n\n"))
	}))
	defer srv.Close()

	p := New(types.AnthropicConfig{APIKey: "test-key", BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "claude-3", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var errMsg string
	for evt := range ch {
		if evt.Type == types.EventError {
			errMsg = evt.Error
		}
	}
	if !strings.Contains(errMsg, "overloaded") {
		t.Errorf("expected 'overloaded', got %q", errMsg)
	}
}
