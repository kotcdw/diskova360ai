package lmstudio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestName(t *testing.T) {
	p := New("http://localhost:1234/v1")
	if got := p.Name(); got != "lmstudio" {
		t.Errorf("expected lmstudio, got %s", got)
	}
}

func TestChatStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"},\"finish_reason\":null}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\" world\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New(srv.URL)
	ch, err := p.Chat(types.ChatRequest{Model: "test", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var msgs []string
	for evt := range ch {
		if evt.Type == types.EventMessage {
			msgs = append(msgs, evt.Content)
		}
	}
	got := ""
	for _, m := range msgs {
		got += m
	}
	if got != "Hello world" {
		t.Errorf("expected 'Hello world', got %q", got)
	}
}

func TestChatNonStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New(srv.URL)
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
	if content != "Hello" {
		t.Errorf("expected 'Hello', got %q", content)
	}
}

func TestChatToolCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"id\":\"call1\",\"type\":\"function\",\"function\":{\"name\":\"read\",\"arguments\":\"{\\\"path\\\":\\\"test.txt\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New(srv.URL)
	ch, err := p.Chat(types.ChatRequest{Model: "test", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var toolCalls []types.ToolCall
	for evt := range ch {
		if evt.Type == types.EventToolCall {
			switch d := evt.Data.(type) {
			case json.RawMessage:
				var tcs []types.ToolCall
				if err := json.Unmarshal(d, &tcs); err == nil {
					toolCalls = append(toolCalls, tcs...)
				}
			}
		}
	}
	if len(toolCalls) == 0 {
		t.Fatal("expected tool call")
	}
	if toolCalls[0].Function.Name != "read" {
		t.Errorf("expected read, got %s", toolCalls[0].Function.Name)
	}
}

func TestChatError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":{"message":"server error"}}`))
	}))
	defer srv.Close()

	p := New(srv.URL)
	ch, err := p.Chat(types.ChatRequest{Model: "test", Stream: true})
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

func TestNewDefault(t *testing.T) {
	p := New("")
	if p.baseURL != "http://localhost:1234/v1" {
		t.Errorf("expected default URL, got %s", p.baseURL)
	}
}
