package bedrock

import (
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestBedrockName(t *testing.T) {
	p := New("us-east-1", "claude-3", "ak", "sk")
	if got := p.Name(); got != "bedrock" {
		t.Errorf("expected bedrock, got %s", got)
	}
}

func TestBedrockBuildPayload(t *testing.T) {
	p := New("us-east-1", "claude-3", "ak", "sk")
	req := types.ChatRequest{
		Model:    "claude-3",
		System:   "be concise",
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
			{Role: types.RoleAssistant, Content: "", ToolCalls: []types.ToolCall{
				{ID: "tc1", Type: "function", Function: types.ToolCallFunction{Name: "search", Arguments: json.RawMessage(`{"q":"test"}`)}},
			}},
			{Role: types.RoleTool, Content: "results", ToolID: "tc1"},
		},
		Tools: []types.ToolDefinition{
			{Name: "search", Description: "search tool"},
		},
	}
	payload := p.buildPayload(req)

	if payload["anthropicVersion"] != "bedrock-2023-05-31" {
		t.Errorf("expected bedrock version header")
	}
	messages := payload["messages"].([]map[string]interface{})
	if len(messages) != 3 {
		t.Errorf("expected 3 messages, got %d", len(messages))
	}
	if payload["system"] == nil {
		t.Error("expected system")
	}
	if payload["tools"] == nil {
		t.Error("expected tools")
	}

	// Verify tool message conversion
	lastMsg := messages[2]
	if lastMsg["role"] != "user" {
		t.Errorf("expected tool role mapped to user, got %s", lastMsg["role"])
	}
}

func TestBedrockBuildPayloadSimple(t *testing.T) {
	p := New("us-east-1", "claude-3", "ak", "sk")
	req := types.ChatRequest{
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
			{Role: types.RoleAssistant, Content: "world"},
		},
	}
	payload := p.buildPayload(req)
	messages := payload["messages"].([]map[string]interface{})
	if len(messages) != 2 {
		t.Errorf("expected 2 messages, got %d", len(messages))
	}
}

func TestBedrockHandleResponseText(t *testing.T) {
	p := New("us-east-1", "claude-3", "ak", "sk")
	ch := make(chan types.StreamEvent, 10)

	body := io.NopCloser(strings.NewReader(`{
		"output": {
			"message": {
				"content": [
					{"type": "text", "text": "Hello from Claude"}
				]
			}
		},
		"stopReason": "end_turn"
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
	if content != "Hello from Claude" {
		t.Errorf("expected 'Hello from Claude', got %q", content)
	}
}

func TestBedrockHandleResponseToolCall(t *testing.T) {
	p := New("us-east-1", "claude-3", "ak", "sk")
	ch := make(chan types.StreamEvent, 10)

	body := io.NopCloser(strings.NewReader(`{
		"output": {
			"message": {
				"content": [
					{"type": "text", "text": "I will search"},
					{
						"type": "toolUse",
						"toolUse": {
							"toolUseId": "tu1",
							"name": "search",
							"input": {"q": "test"}
						}
					}
				]
			}
		},
		"stopReason": "tool_use"
	}`))

	go func() {
		defer close(ch)
		p.handleResponse(body, ch)
	}()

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

func TestBedrockHandleResponseNoOutput(t *testing.T) {
	p := New("us-east-1", "claude-3", "ak", "sk")
	ch := make(chan types.StreamEvent, 10)

	body := io.NopCloser(strings.NewReader(`{}`))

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
