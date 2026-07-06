package google

import (
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestGoogleName(t *testing.T) {
	p := New(types.GoogleConfig{})
	if got := p.Name(); got != "google" {
		t.Errorf("expected google, got %s", got)
	}
}

func TestGoogleBuildPayload(t *testing.T) {
	p := New(types.GoogleConfig{})
	req := types.ChatRequest{
		Model:    "gemini-pro",
		System:   "be helpful",
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
			{Role: types.RoleAssistant, Content: "hi", ToolCalls: []types.ToolCall{
				{ID: "tc1", Type: "function", Function: types.ToolCallFunction{Name: "read", Arguments: json.RawMessage(`{}`)}},
			}},
			{Role: types.RoleTool, Content: "result", ToolID: "tc1", ToolName: "read"},
		},
		Tools: []types.ToolDefinition{
			{Name: "read", Description: "read files"},
		},
	}
	payload := p.buildPayload(req)

	contents := payload["contents"].([]map[string]interface{})
	if len(contents) != 3 {
		t.Errorf("expected 3 contents, got %d", len(contents))
	}
	if payload["systemInstruction"] == nil {
		t.Error("expected systemInstruction")
	}
	if payload["tools"] == nil {
		t.Error("expected tools")
	}
	parts := contents[1]["parts"].([]map[string]interface{})
	if len(parts) < 2 {
		t.Fatal("expected at least 2 parts (text + functionCall)")
	}
	if parts[1]["functionCall"] == nil {
		t.Error("expected functionCall in assistant message")
	}
}

func TestGoogleResponseText(t *testing.T) {
	p := New(types.GoogleConfig{})
	ch := make(chan types.StreamEvent, 10)

	body := io.NopCloser(strings.NewReader(`{
		"candidates": [{
			"content": {
				"parts": [{"text": "Hello from Gemini"}],
				"role": "model"
			},
			"finishReason": "STOP"
		}]
	}`))

	go func() {
		defer close(ch)
		p.handleResponse(body, ch)
	}()

	var content string
	for evt := range ch {
		if evt.Type == types.EventMessage {
			content += evt.Content
		}
	}
	if content != "Hello from Gemini" {
		t.Errorf("expected 'Hello from Gemini', got %q", content)
	}
}

func TestGoogleResponseToolCall(t *testing.T) {
	p := New(types.GoogleConfig{})
	ch := make(chan types.StreamEvent, 10)

	body := io.NopCloser(strings.NewReader(`{
		"candidates": [{
			"content": {
				"parts": [{"functionCall": {"name": "read", "args": {"path": "test.txt"}}}],
				"role": "model"
			},
			"finishReason": "STOP"
		}]
	}`))

	go func() {
		defer close(ch)
		p.handleResponse(body, ch)
	}()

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

func TestGoogleResponseError(t *testing.T) {
	p := New(types.GoogleConfig{})
	ch := make(chan types.StreamEvent, 10)

	body := io.NopCloser(strings.NewReader(`{
		"error": {"message": "API key not valid"}
	}`))

	go func() {
		defer close(ch)
		p.handleResponse(body, ch)
	}()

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

func TestGoogleResponseEmpty(t *testing.T) {
	p := New(types.GoogleConfig{})
	ch := make(chan types.StreamEvent, 10)

	body := io.NopCloser(strings.NewReader(`{"candidates": []}`))

	go func() {
		defer close(ch)
		p.handleResponse(body, ch)
	}()

	gotDone := false
	for evt := range ch {
		if evt.Type == types.EventDone {
			gotDone = true
		}
	}
	if !gotDone {
		t.Error("expected EventDone")
	}
}
