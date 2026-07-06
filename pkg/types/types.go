package types

import (
	"encoding/json"
	"time"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleSystem    Role = "system"
	RoleTool      Role = "tool"
)

type Message struct {
	ID        string          `json:"id"`
	Role      Role            `json:"role"`
	Content   string          `json:"content"`
	ToolCalls []ToolCall      `json:"tool_calls,omitempty"`
	ToolID    string          `json:"tool_id,omitempty"`
	ToolName  string          `json:"tool_name,omitempty"`
	Metadata  json.RawMessage `json:"metadata,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

type Session struct {
	ID        string    `json:"id"`
	Messages  []Message `json:"messages"`
	AgentID   string    `json:"agent_id"`
	Model     string    `json:"model"`
	Provider  string    `json:"provider"`
	Project   string    `json:"project"`
	UserID    string    `json:"user_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

type ToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function ToolCallFunction `json:"function"`
}

type ToolCallFunction struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ToolResult struct {
	ToolID  string        `json:"tool_id"`
	Content string        `json:"content"`
	Success bool          `json:"success"`
	Error   string        `json:"error,omitempty"`
	Data    []byte        `json:"data,omitempty"`
}

type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type Tool interface {
	Name() string
	Definition() ToolDefinition
	Execute(ctx ToolContext, args json.RawMessage) ToolResult
}

type ToolContext struct {
	SessionID  string
	WorkDir    string
	Permission PermissionChecker
}

type PermissionChecker interface {
	CanExecute(sessionID, agentID, toolName string) bool
}

type EventType string

const (
	EventMessage    EventType = "message"
	EventToolCall   EventType = "tool_call"
	EventToolResult EventType = "tool_result"
	EventError      EventType = "error"
	EventDone       EventType = "done"
)

type StreamEvent struct {
	Type    EventType   `json:"type"`
	Content string      `json:"content,omitempty"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

type LLMProvider interface {
	Name() string
	Chat(req ChatRequest) (<-chan StreamEvent, error)
}

type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Tools    []ToolDefinition `json:"tools,omitempty"`
	System   string    `json:"system,omitempty"`
	Stream   bool      `json:"stream"`
	MaxTokens int      `json:"max_tokens,omitempty"`
	Temperature float64 `json:"temperature,omitempty"`
}

type AgentType string

const (
	AgentBuild   AgentType = "build"
	AgentPlan    AgentType = "plan"
	AgentExplore AgentType = "explore"
	AgentGeneral AgentType = "general"
)

type AgentConfig struct {
	ID          AgentType        `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Model       string           `json:"model"`
	Provider    string           `json:"provider"`
	System      string           `json:"system"`
	Tools       []string         `json:"tools"`
	Permissions PermissionConfig `json:"permissions"`
}

type PermissionConfig struct {
	AllowBash    bool `json:"allow_bash"`
	AllowWrite   bool `json:"allow_write"`
	AllowEdit    bool `json:"allow_edit"`
	AllowDelete  bool `json:"allow_delete"`
	AllowNetwork bool `json:"allow_network"`
	ConfirmBash  bool `json:"confirm_bash"`
	ConfirmWrite bool `json:"confirm_write"`
}

type DiskovaConfig struct {
	Agents    []AgentConfig          `json:"agents"`
	Providers ProviderConfig         `json:"providers"`
	Server    ServerConfig           `json:"server"`
	Session   SessionConfig          `json:"session"`
	UI        UIConfig               `json:"ui"`
	MCP       []MCPConfig            `json:"mcp"`
}

type ProviderConfig struct {
	OpenAI    OpenAIConfig       `json:"openai"`
	Anthropic AnthropicConfig    `json:"anthropic"`
	Google    GoogleConfig       `json:"google"`
	Ollama    OllamaConfig       `json:"ollama"`
	Groq      GroqConfig         `json:"groq"`
	Bedrock   BedrockConfig      `json:"bedrock"`
	Azure     AzureConfig        `json:"azure"`
	LMStudio  LMStudioConfig     `json:"lmstudio"`
	Dynamic   []DynamicConfig    `json:"dynamic"`
}

type DynamicConfig struct {
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	APIKey    string `json:"api_key"`
	Model     string `json:"model"`
	HeaderKey string `json:"header_key"`
	HeaderVal string `json:"header_val"`
}

type OpenAIConfig struct {
	APIKey  string `json:"api_key"`
	BaseURL string `json:"base_url"`
}

type AnthropicConfig struct {
	APIKey  string `json:"api_key"`
	BaseURL string `json:"base_url"`
}

type GoogleConfig struct {
	APIKey  string `json:"api_key"`
	Project string `json:"project"`
	Model   string `json:"model"`
}

type OllamaConfig struct {
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
}

type GroqConfig struct {
	APIKey  string `json:"api_key"`
	BaseURL string `json:"base_url"`
}

type BedrockConfig struct {
	Region    string `json:"region"`
	ModelID   string `json:"model_id"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
}

type AzureConfig struct {
	APIKey     string `json:"api_key"`
	BaseURL    string `json:"base_url"`
	Deployment string `json:"deployment"`
	APIVersion string `json:"api_version"`
}

type LMStudioConfig struct {
	BaseURL string `json:"base_url"`
}

type ServerConfig struct {
	Host        string     `json:"host"`
	Port        int        `json:"port"`
	Auth        AuthConfig `json:"auth"`
}

type AuthConfig struct {
	Enabled     bool              `json:"enabled"`
	APIKeys     map[string]string `json:"api_keys"`      // key -> user_id
	HeaderName  string            `json:"header_name"`   // default: "Authorization"
	TokenPrefix string            `json:"token_prefix"`  // default: "Bearer "
}

type SessionConfig struct {
	DBPath string `json:"db_path"`
}

type UIConfig struct {
	Theme string `json:"theme"`
}

type MCPConfig struct {
	Name     string `json:"name"`
	Command  string `json:"command"`
	Args     []string `json:"args"`
	Transport string `json:"transport"`
}
