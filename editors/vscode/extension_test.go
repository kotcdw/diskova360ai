package vscode

import (
	"encoding/json"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestDefaultExtensionCapabilities(t *testing.T) {
	caps := DefaultExtensionCapabilities()
	if caps.ProtocolVersion != ProtocolVersion {
		t.Errorf("expected %s, got %s", ProtocolVersion, caps.ProtocolVersion)
	}
	if caps.Editor != "vscode" {
		t.Errorf("expected vscode, got %s", caps.Editor)
	}
	if len(caps.Features) == 0 {
		t.Error("expected at least 1 feature")
	}
	hasChat := false
	for _, f := range caps.Features {
		if f == "chat" {
			hasChat = true
		}
	}
	if !hasChat {
		t.Error("expected chat feature")
	}
}

func TestHandleInitialize(t *testing.T) {
	params := InitializeParams{
		WorkspaceRoot: "/home/user/project",
		ClientInfo: struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}{
			Name:    "VSCode",
			Version: "1.90.0",
		},
	}
	data, _ := json.Marshal(params)

	agents := []types.AgentConfig{
		{ID: "build", Name: "Build Agent", Model: "gpt-4", Provider: "openai"},
	}

	result, err := HandleInitialize(json.RawMessage(data), agents)
	if err != nil {
		t.Fatal(err)
	}

	var initResult InitializeResult
	if err := json.Unmarshal(result, &initResult); err != nil {
		t.Fatal(err)
	}
	if initResult.ProtocolVersion != ProtocolVersion {
		t.Errorf("expected %s, got %s", ProtocolVersion, initResult.ProtocolVersion)
	}
	if initResult.ServerName != "DiskovaAI" {
		t.Errorf("expected DiskovaAI, got %s", initResult.ServerName)
	}
	if len(initResult.Agents) != 1 {
		t.Errorf("expected 1 agent, got %d", len(initResult.Agents))
	}
}

func TestHandleInitializeInvalidJSON(t *testing.T) {
	_, err := HandleInitialize(json.RawMessage(`{invalid}`), nil)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestHandleChat(t *testing.T) {
	params := ChatParams{
		SessionID: "sess-123",
		Message:   "hello",
		AgentID:   "build",
	}
	data, _ := json.Marshal(params)

	result, err := HandleChat(json.RawMessage(data), nil)
	if err != nil {
		t.Fatal(err)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(result, &resp); err != nil {
		t.Fatal(err)
	}
	if resp["success"] != true {
		t.Error("expected success=true")
	}
	if resp["message"] != "hello" {
		t.Errorf("expected 'hello', got %v", resp["message"])
	}
}

func TestHandleChatInvalidParams(t *testing.T) {
	_, err := HandleChat(json.RawMessage(`{bad}`), nil)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestNewSession(t *testing.T) {
	sess := NewSession()
	if sess.ID == "" {
		t.Fatal("expected non-empty session ID")
	}
	if sess.AgentID != "build" {
		t.Errorf("expected build, got %s", sess.AgentID)
	}
	if sess.Provider != "openai" {
		t.Errorf("expected openai, got %s", sess.Provider)
	}
	if sess.Model != "gpt-4o" {
		t.Errorf("expected gpt-4o, got %s", sess.Model)
	}
}

func TestInitializeResultMarshal(t *testing.T) {
	result := InitializeResult{
		ProtocolVersion: ProtocolVersion,
		ServerName:      "DiskovaAI",
		ServerVersion:   "0.1.0",
		Capabilities:    []string{"chat", "sessions"},
		Agents: []types.AgentConfig{
			{ID: "build", Name: "Build", Model: "gpt-4", Provider: "openai"},
		},
		DefaultAgent: "build",
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}

	var decoded InitializeResult
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.DefaultAgent != "build" {
		t.Errorf("expected build, got %s", decoded.DefaultAgent)
	}
}

func TestVSCodeRequestEnvelope(t *testing.T) {
	req := VSCodeRequest{
		ID:     "1",
		Method: MethodChat,
		Params: json.RawMessage(`{"message":"hello"}`),
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}

	var decoded VSCodeRequest
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Method != MethodChat {
		t.Errorf("expected %s, got %s", MethodChat, decoded.Method)
	}
}

func TestVSCodeResponseEnvelope(t *testing.T) {
	resp := VSCodeResponse{
		ID:     "1",
		Result: json.RawMessage(`{"success":true}`),
	}
	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}

	var decoded VSCodeResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Error != nil {
		t.Fatal("expected no error")
	}
}

func TestVSCodeResponseError(t *testing.T) {
	errMsg := "method not found"
	resp := VSCodeResponse{
		ID:    "1",
		Error: &errMsg,
	}
	data, _ := json.Marshal(resp)

	var decoded VSCodeResponse
	json.Unmarshal(data, &decoded)
	if decoded.Error == nil || *decoded.Error != "method not found" {
		t.Errorf("expected 'method not found', got %v", decoded.Error)
	}
}

func TestApplyEditParams(t *testing.T) {
	p := ApplyEditParams{
		URI:     "file:///test.go",
		Version: 1,
	}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}

	var decoded ApplyEditParams
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.URI != "file:///test.go" {
		t.Errorf("expected file:///test.go, got %s", decoded.URI)
	}
}

func TestProtocolConstants(t *testing.T) {
	if MethodInitialize != "initialize" {
		t.Errorf("expected initialize, got %s", MethodInitialize)
	}
	if MethodChat != "chat" {
		t.Errorf("expected chat, got %s", MethodChat)
	}
	if MethodChatStream != "chat/stream" {
		t.Errorf("expected chat/stream, got %s", MethodChatStream)
	}
	if MethodApplyEdit != "textDocument/applyEdit" {
		t.Errorf("expected textDocument/applyEdit, got %s", MethodApplyEdit)
	}
	if MethodListSessions != "sessions/list" {
		t.Errorf("expected sessions/list, got %s", MethodListSessions)
	}
}
