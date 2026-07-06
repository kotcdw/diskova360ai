package types

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMessageCreation(t *testing.T) {
	now := time.Now()
	msg := Message{
		ID:        "msg-1",
		Role:      RoleUser,
		Content:   "hello",
		CreatedAt: now,
	}
	if msg.Role != RoleUser {
		t.Errorf("expected RoleUser, got %s", msg.Role)
	}
	if msg.Content != "hello" {
		t.Errorf("expected hello, got %s", msg.Content)
	}
}

func TestToolCallJSON(t *testing.T) {
	args := json.RawMessage(`{"file_path":"test.go"}`)
	tc := ToolCall{
		ID:   "call-1",
		Type: "function",
		Function: ToolCallFunction{
			Name:      "read",
			Arguments: args,
		},
	}
	data, err := json.Marshal(tc)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	var decoded ToolCall
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if decoded.Function.Name != "read" {
		t.Errorf("expected read, got %s", decoded.Function.Name)
	}
}

func TestAgentConfigDefaults(t *testing.T) {
	cfg := AgentConfig{
		ID:   AgentBuild,
		Name: "build",
		Permissions: PermissionConfig{
			AllowBash:  true,
			AllowWrite: true,
		},
	}
	if cfg.ID != AgentBuild {
		t.Errorf("expected AgentBuild, got %s", cfg.ID)
	}
	if !cfg.Permissions.AllowBash {
		t.Error("expected AllowBash true")
	}
}

func TestStreamEventTypes(t *testing.T) {
	events := []struct {
		event StreamEvent
		etype EventType
	}{
		{StreamEvent{Type: EventMessage, Content: "hi"}, EventMessage},
		{StreamEvent{Type: EventToolCall}, EventToolCall},
		{StreamEvent{Type: EventToolResult}, EventToolResult},
		{StreamEvent{Type: EventError, Error: "fail"}, EventError},
		{StreamEvent{Type: EventDone}, EventDone},
	}
	for _, e := range events {
		if e.event.Type != e.etype {
			t.Errorf("expected %s, got %s", e.etype, e.event.Type)
		}
	}
}

func TestRoleConstants(t *testing.T) {
	if RoleUser != "user" {
		t.Errorf("expected user, got %s", RoleUser)
	}
	if RoleAssistant != "assistant" {
		t.Errorf("expected assistant, got %s", RoleAssistant)
	}
	if RoleSystem != "system" {
		t.Errorf("expected system, got %s", RoleSystem)
	}
	if RoleTool != "tool" {
		t.Errorf("expected tool, got %s", RoleTool)
	}
}

func TestAgentTypeConstants(t *testing.T) {
	if AgentBuild != "build" {
		t.Errorf("expected build, got %s", AgentBuild)
	}
	if AgentPlan != "plan" {
		t.Errorf("expected plan, got %s", AgentPlan)
	}
	if AgentExplore != "explore" {
		t.Errorf("expected explore, got %s", AgentExplore)
	}
}
