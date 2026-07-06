// DiskovaAI VS Code Extension Protocol
// This defines the LSP-based protocol that a VS Code extension would use
// to communicate with the DiskovaAI server.
//
// The VS Code extension itself is distributed as a .vsix package.
// This file documents the protocol and provides a reference implementation
// for the server-side endpoints that the extension calls.

package vscode

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/diskovaai/diskovaai/pkg/types"
)

// Protocol version
const ProtocolVersion = "1.0.0"

// ExtensionCapabilities describes what the VS Code extension can do.
type ExtensionCapabilities struct {
	ProtocolVersion string   `json:"protocol_version"`
	Editor          string   `json:"editor"`
	Version         string   `json:"version"`
	Features        []string `json:"features"`
}

// VSCodeRequest is the envelope for requests from the extension to the server.
type VSCodeRequest struct {
	ID      string          `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// VSCodeResponse is the envelope for responses from the server to the extension.
type VSCodeResponse struct {
	ID      string          `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *string         `json:"error,omitempty"`
}

// Supported methods
const (
	MethodInitialize             = "initialize"
	MethodShutdown               = "shutdown"
	MethodChat                   = "chat"
	MethodChatStream             = "chat/stream"
	MethodApplyEdit              = "textDocument/applyEdit"
	MethodGetDocument            = "textDocument/get"
	MethodGetDiagnostics         = "textDocument/diagnostics"
	MethodListSessions           = "sessions/list"
	MethodCreateSession          = "sessions/create"
	MethodDeleteSession          = "sessions/delete"
	MethodListAgents             = "agents/list"
	MethodSwitchAgent            = "agents/switch"
	MethodGetTokenUsage          = "tokens/usage"
)

// InitializeParams is sent by the extension on startup.
type InitializeParams struct {
	WorkspaceRoot string `json:"workspaceRoot"`
	ClientInfo    struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"clientInfo"`
}

// InitializeResult is returned after successful initialization.
type InitializeResult struct {
	ProtocolVersion string   `json:"protocolVersion"`
	ServerName      string   `json:"serverName"`
	ServerVersion   string   `json:"serverVersion"`
	Capabilities    []string `json:"capabilities"`
	Agents          []types.AgentConfig `json:"agents"`
	DefaultAgent    string   `json:"defaultAgent"`
}

// ChatParams is sent when the user sends a message.
type ChatParams struct {
	SessionID string `json:"sessionId"`
	Message   string `json:"message"`
	AgentID   string `json:"agentId,omitempty"`
}

// ApplyEditParams is sent when the extension wants the server to apply edits.
type ApplyEditParams struct {
	URI     string `json:"uri"`
	Version int    `json:"version"`
	Edits   []struct {
		Range struct {
			Start struct{ Line, Character int } `json:"start"`
			End   struct{ Line, Character int } `json:"end"`
		} `json:"range"`
		NewText string `json:"newText"`
	} `json:"edits"`
}

func DefaultExtensionCapabilities() ExtensionCapabilities {
	return ExtensionCapabilities{
		ProtocolVersion: ProtocolVersion,
		Editor:          "vscode",
		Version:         "1.0.0",
		Features: []string{
			"chat",
			"streaming",
			"applyEdit",
			"diagnostics",
			"sessions",
			"agents",
			"tokenUsage",
		},
	}
}

func HandleInitialize(params json.RawMessage, agents []types.AgentConfig) ([]byte, error) {
	var p InitializeParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid initialize params: %w", err)
	}
	result := InitializeResult{
		ProtocolVersion: ProtocolVersion,
		ServerName:      "DiskovaAI",
		ServerVersion:   "0.1.0",
		Capabilities:    DefaultExtensionCapabilities().Features,
		Agents:          agents,
		DefaultAgent:    "build",
	}
	return json.Marshal(result)
}

func HandleChat(params json.RawMessage, agt interface{ Run(...interface{}) }) ([]byte, error) {
	var p ChatParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid chat params: %w", err)
	}
	result := map[string]interface{}{
		"success": true,
		"message": p.Message,
		"time":    time.Now(),
	}
	return json.Marshal(result)
}

func NewSession() *types.Session {
	return &types.Session{
		ID:        fmt.Sprintf("vsc-%d", time.Now().UnixNano()),
		AgentID:   "build",
		Model:     "gpt-4o",
		Provider:  "openai",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}
