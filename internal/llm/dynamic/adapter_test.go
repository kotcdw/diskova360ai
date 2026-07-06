package dynamic

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestDynamicName(t *testing.T) {
	p := New(Config{Name: "custom"})
	if got := p.Name(); got != "custom" {
		t.Errorf("expected custom, got %s", got)
	}
}

func TestDynamicChatSync(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		resp := chatResponse{
			Choices: []chatChoice{
				{Message: &chatMessage{Content: "Hello"}, FinishReason: "stop"},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p := New(Config{Name: "test", BaseURL: srv.URL, Model: "test-model"})
	ch, err := p.Chat(types.ChatRequest{Model: "test-model", Stream: false})
	if err != nil {
		t.Fatal(err)
	}

	var content string
	for evt := range ch {
		if evt.Type == types.EventMessage {
			content += evt.Content
		}
	}
	if content != "Hello" {
		t.Errorf("expected 'Hello', got %q", content)
	}
}

func TestDynamicChatStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"},\"finish_reason\":null}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\" there\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New(Config{Name: "test", BaseURL: srv.URL, Model: "test-model"})
	ch, err := p.Chat(types.ChatRequest{Model: "test-model", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var content string
	for evt := range ch {
		if evt.Type == types.EventMessage {
			content += evt.Content
		}
	}
	if content != "Hi there" {
		t.Errorf("expected 'Hi there', got %q", content)
	}
}

func TestDynamicChatAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := chatResponse{
			Error: &apiError{Message: "rate limit exceeded"},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p := New(Config{Name: "test", BaseURL: srv.URL, Model: "test-model"})
	ch, err := p.Chat(types.ChatRequest{Model: "test-model", Stream: false})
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

func TestDynamicChatCustomHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "Bearer mykey" {
			t.Errorf("expected custom header, got %s", r.Header.Get("X-API-Key"))
		}
		json.NewEncoder(w).Encode(chatResponse{
			Choices: []chatChoice{
				{Message: &chatMessage{Content: "ok"}, FinishReason: "stop"},
			},
		})
	}))
	defer srv.Close()

	p := New(Config{
		Name:      "custom-header",
		BaseURL:   srv.URL,
		Model:     "test",
		APIKey:    "mykey",
		HeaderKey: "X-API-Key",
		HeaderVal: "Bearer ",
	})
	ch, err := p.Chat(types.ChatRequest{Model: "test", Stream: false})
	if err != nil {
		t.Fatal(err)
	}

	var content string
	for evt := range ch {
		if evt.Type == types.EventMessage {
			content += evt.Content
		}
	}
	if content != "ok" {
		t.Errorf("expected 'ok', got %q", content)
	}
}

func TestDynamicWithSystemMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) == 0 || req.Messages[0].Role != "system" {
			t.Errorf("expected system message first")
		}
		if req.Messages[0].Content != "be helpful" {
			t.Errorf("expected 'be helpful', got %q", req.Messages[0].Content)
		}
		json.NewEncoder(w).Encode(chatResponse{
			Choices: []chatChoice{
				{Message: &chatMessage{Content: "ok"}, FinishReason: "stop"},
			},
		})
	}))
	defer srv.Close()

	p := New(Config{Name: "test", BaseURL: srv.URL, Model: "test-model"})
	p.Chat(types.ChatRequest{Model: "test", System: "be helpful", Stream: false})
}
