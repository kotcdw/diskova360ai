package ollama

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestOllamaName(t *testing.T) {
	p := New(types.OllamaConfig{})
	if got := p.Name(); got != "ollama" {
		t.Errorf("expected ollama, got %s", got)
	}
}

func TestOllamaChat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message":{"role":"assistant","content":"Hello"},"done":false}` + "\n"))
		w.Write([]byte(`{"message":{"role":"assistant","content":" world"},"done_reason":"stop","done":true}` + "\n"))
	}))
	defer srv.Close()

	p := New(types.OllamaConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "llama3", Stream: true})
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

func TestOllamaToolCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message":{"role":"assistant","content":"","tool_calls":[{"type":"function","function":{"name":"read","arguments":{"path":"test.txt"}}}]},"done_reason":"tool_calls","done":true}` + "\n"))
	}))
	defer srv.Close()

	p := New(types.OllamaConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "llama3", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var toolCall types.ToolCall
	for evt := range ch {
		if evt.Type == types.EventToolCall {
			toolCall = evt.Data.(types.ToolCall)
		}
	}
	if toolCall.Function.Name != "read" {
		t.Errorf("expected read, got %s", toolCall.Function.Name)
	}
}

func TestOllamaError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"error":"model not found"}` + "\n"))
	}))
	defer srv.Close()

	p := New(types.OllamaConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "llama3", Stream: true})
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
		t.Fatal("expected error message")
	}
}

func TestOllamaBuildPayload(t *testing.T) {
	p := New(types.OllamaConfig{})
	req := types.ChatRequest{
		Model:  "llama3",
		System: "be helpful",
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
		},
	}
	payload := p.buildPayload(req)
	if payload["model"] != "llama3" {
		t.Errorf("expected llama3, got %v", payload["model"])
	}
	msgs := payload["messages"].([]map[string]interface{})
	if len(msgs) != 2 {
		t.Errorf("expected 2 messages, got %d", len(msgs))
	}
}

func TestOllamaHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	p := New(types.OllamaConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "llama3", Stream: true})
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
