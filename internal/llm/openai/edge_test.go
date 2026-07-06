package openai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestChatWithNilConfig(t *testing.T) {
	p := New(types.OpenAIConfig{})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
	if err != nil {
		t.Fatal(err)
	}
	for evt := range ch {
		if evt.Type == types.EventError && evt.Error != "" {
			return
		}
	}
	t.Fatal("expected error for nil config (no base URL)")
}

func TestChatConnectionRefused(t *testing.T) {
	p := New(types.OpenAIConfig{BaseURL: "http://127.0.0.1:1"})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
	if err != nil {
		t.Fatal(err)
	}
	var hasErr bool
	for evt := range ch {
		if evt.Type == types.EventError {
			hasErr = true
		}
	}
	if !hasErr {
		t.Fatal("expected connection error")
	}
}

func TestEmptyStreamingChunks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{},\"finish_reason\":null}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New(types.OpenAIConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
	if err != nil {
		t.Fatal(err)
	}
	gotContent := false
	for evt := range ch {
		if evt.Type == types.EventMessage && evt.Content != "" {
			gotContent = true
		}
	}
	if gotContent {
		t.Fatal("expected no content from empty delta chunks")
	}
}

func TestHTTP429RateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error":{"message":"rate limit exceeded"}}`))
	}))
	defer srv.Close()

	p := New(types.OpenAIConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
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
		t.Fatal("expected error for 429")
	}
}

func TestHTTP500ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	p := New(types.OpenAIConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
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
		t.Fatal("expected error for 500")
	}
}

func TestMalformedSSEStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: not json\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New(types.OpenAIConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
	if err != nil {
		t.Fatal(err)
	}
	var done bool
	for evt := range ch {
		if evt.Type == types.EventDone {
			done = true
		}
	}
	if !done {
		t.Fatal("expected done event even after malformed SSE")
	}
}

func TestBuildPayloadEdgeCases(t *testing.T) {
	p := New(types.OpenAIConfig{})
	tests := []struct {
		name string
		req  types.ChatRequest
	}{
		{"empty messages", types.ChatRequest{Model: "gpt-4", Messages: []types.Message{}}},
		{"nil messages", types.ChatRequest{Model: "gpt-4"}},
		{"nil tools", types.ChatRequest{Model: "gpt-4", Messages: []types.Message{{Role: types.RoleUser, Content: "hi"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := p.buildPayload(tt.req)
			_, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBuildPayloadToolWithNoCalls(t *testing.T) {
	p := New(types.OpenAIConfig{})
	req := types.ChatRequest{
		Model:   "gpt-4",
		Stream:  true,
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
		},
		Tools: []types.ToolDefinition{
			{Name: "test", Description: "test tool", Parameters: json.RawMessage(`{"type":"object"}`)},
		},
	}
	payload := p.buildPayload(req)
	tools := payload["tools"].([]types.ToolDefinition)
	if len(tools) != 1 {
		t.Errorf("expected 1 tool, got %d", len(tools))
	}
}

func TestBuildPayloadContentEmpty(t *testing.T) {
	p := New(types.OpenAIConfig{})
	req := types.ChatRequest{
		Model:   "gpt-4",
		Stream:  false,
		Messages: []types.Message{
			{Role: types.RoleUser, Content: ""},
		},
	}
	payload := p.buildPayload(req)
	msgs := payload["messages"].([]map[string]interface{})
	if msgs[0]["content"] != "" {
		t.Errorf("expected empty content, got %v", msgs[0]["content"])
	}
}

func TestBuildPayloadMultipleToolCalls(t *testing.T) {
	p := New(types.OpenAIConfig{})
	req := types.ChatRequest{
		Model:  "gpt-4",
		Stream: true,
		Messages: []types.Message{
			{Role: types.RoleAssistant, Content: "", ToolCalls: []types.ToolCall{
				{ID: "tc1", Type: "function", Function: types.ToolCallFunction{Name: "read", Arguments: json.RawMessage(`{}`)}},
				{ID: "tc2", Type: "function", Function: types.ToolCallFunction{Name: "write", Arguments: json.RawMessage(`{"data":"x"}`)}},
			}},
			{Role: types.RoleTool, Content: "ok", ToolID: "tc1"},
			{Role: types.RoleTool, Content: "done", ToolID: "tc2"},
		},
	}
	payload := p.buildPayload(req)
	msgs := payload["messages"].([]map[string]interface{})
	if len(msgs) != 3 {
		t.Errorf("expected 3 messages, got %d", len(msgs))
	}
}

func TestBuildPayloadSystemOnly(t *testing.T) {
	p := New(types.OpenAIConfig{})
	req := types.ChatRequest{
		Model:   "gpt-4",
		System:  "You are a helpful assistant.",
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
		},
	}
	payload := p.buildPayload(req)
	msgs := payload["messages"].([]map[string]interface{})
	if len(msgs) != 2 {
		t.Errorf("expected 2 messages (system+user), got %d", len(msgs))
	}
	sysMsgs := 0
	for _, m := range msgs {
		if m["role"] == "system" {
			sysMsgs++
		}
	}
	if sysMsgs != 1 {
		t.Errorf("expected 1 system message, got %d", sysMsgs)
	}
}

func TestModelEmptyWithBaseURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":{"message":"model is required"}}`))
	}))
	defer srv.Close()

	p := New(types.OpenAIConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "", Stream: true})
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
		t.Fatal("expected error for empty model")
	}
}
