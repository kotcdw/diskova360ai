package groq

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestGroqName(t *testing.T) {
	p := New("test-key", "")
	if got := p.Name(); got != "groq" {
		t.Errorf("expected groq, got %s", got)
	}
}

func TestGroqNewDefault(t *testing.T) {
	p := New("test-key", "")
	if p.baseURL != "https://api.groq.com/openai/v1" {
		t.Errorf("expected default URL, got %s", p.baseURL)
	}
}

func TestGroqChat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("expected Bearer test-key, got %s", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"},\"finish_reason\":null}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\" world\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New("test-key", srv.URL)
	ch, err := p.Chat(types.ChatRequest{Model: "mixtral", Stream: true})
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

func TestGroqError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error":{"message":"rate limited"}}`))
	}))
	defer srv.Close()

	p := New("test-key", srv.URL)
	ch, err := p.Chat(types.ChatRequest{Model: "mixtral", Stream: true})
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

func TestGroqBuildPayload(t *testing.T) {
	p := New("key", "")
	req := types.ChatRequest{
		Model:  "mixtral",
		System: "be concise",
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
		},
		Tools: []types.ToolDefinition{
			{Name: "search"},
		},
	}
	payload := p.buildPayload(req)
	if payload["model"] != "mixtral" {
		t.Errorf("expected mixtral, got %v", payload["model"])
	}
	msgs := payload["messages"].([]map[string]interface{})
	if len(msgs) != 2 {
		t.Errorf("expected 2 messages, got %d", len(msgs))
	}
	if payload["tools"] == nil {
		t.Error("expected tools")
	}
}
