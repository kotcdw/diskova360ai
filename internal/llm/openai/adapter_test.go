package openai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestName(t *testing.T) {
	p := New(types.OpenAIConfig{})
	if got := p.Name(); got != "openai" {
		t.Errorf("expected openai, got %s", got)
	}
}

func TestOpenAIChatStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"},\"finish_reason\":null}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\" there\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New(types.OpenAIConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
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

func TestOpenAIChatNonStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]interface{}{"content": "Hello", "role": "assistant"}, "finish_reason": "stop"},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p := New(types.OpenAIConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: false})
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

func TestOpenAIChatToolCallStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"id\":\"call1\",\"type\":\"function\",\"function\":{\"name\":\"read_file\",\"arguments\":\"{\\\"path\\\":\\\"test.txt\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New(types.OpenAIConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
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
	if toolCalls[0].Function.Name != "read_file" {
		t.Errorf("expected read_file, got %s", toolCalls[0].Function.Name)
	}
}

func TestOpenAIChatToolCallNonStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]interface{}{
					"content": "",
					"tool_calls": []map[string]interface{}{
						{"index": 0, "id": "call1", "type": "function", "function": map[string]interface{}{
							"name": "read_file", "arguments": `{"path":"test.txt"}`,
						}},
					},
				}, "finish_reason": "tool_calls"},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p := New(types.OpenAIConfig{BaseURL: srv.URL})
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: false})
	if err != nil {
		t.Fatal(err)
	}

	var toolCalls []types.ToolCall
	for evt := range ch {
		if evt.Type == types.EventToolCall {
			switch d := evt.Data.(type) {
			case []types.ToolCall:
				toolCalls = append(toolCalls, d...)
			}
		}
	}
	if len(toolCalls) == 0 {
		t.Fatal("expected tool call")
	}
	if toolCalls[0].Function.Name != "read_file" {
		t.Errorf("expected read_file, got %s", toolCalls[0].Function.Name)
	}
}

func TestOpenAIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":{"message":"invalid API key"}}`))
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
		t.Fatal("expected error message")
	}
}

func TestOpenAIBuildPayload(t *testing.T) {
	p := New(types.OpenAIConfig{})
	req := types.ChatRequest{
		Model:   "gpt-4",
		Stream:  true,
		System:  "be helpful",
		MaxTokens: 100,
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
			{Role: types.RoleAssistant, Content: "hi", ToolCalls: []types.ToolCall{
				{ID: "tc1", Type: "function", Function: types.ToolCallFunction{Name: "read", Arguments: json.RawMessage(`{}`)}},
			}},
			{Role: types.RoleTool, Content: "result", ToolID: "tc1"},
		},
		Tools: []types.ToolDefinition{
			{Name: "read", Description: "read a file"},
		},
	}
	payload := p.buildPayload(req)

	if payload["model"] != "gpt-4" {
		t.Errorf("expected gpt-4, got %v", payload["model"])
	}
	if payload["stream"] != true {
		t.Errorf("expected stream=true")
	}
	msgs := payload["messages"].([]map[string]interface{})
	if len(msgs) != 4 {
		t.Errorf("expected 4 messages (system+3), got %d", len(msgs))
	}
	if msgs[3]["tool_call_id"] != "tc1" {
		t.Errorf("expected tool_call_id tc1")
	}
}
