// Package config handles loading, merging, and resolving DiskovaAI
// configuration from JSON files, environment variables, and defaults.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/diskovaai/diskovaai/pkg/types"
)

const DefaultConfigName = "diskovaai.json"

func DefaultConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".diskovaai", DefaultConfigName)
}

func ProjectConfigPath() string {
	return filepath.Join(".diskovaai", DefaultConfigName)
}

func LoadConfig(paths ...string) (*types.DiskovaConfig, error) {
	cfg := defaultConfig()

	if len(paths) > 0 && paths[0] != "" {
		if err := loadFromFile(paths[0], cfg); err != nil {
			return nil, err
		}
		return cfg, nil
	}

	projectPath := ProjectConfigPath()
	if _, err := os.Stat(projectPath); err == nil {
		if err := loadFromFile(projectPath, cfg); err != nil {
			return nil, err
		}
		return cfg, nil
	}

	userPath := DefaultConfigPath()
	if _, err := os.Stat(userPath); err == nil {
		if err := loadFromFile(userPath, cfg); err != nil {
			return nil, err
		}
	}

	return cfg, nil
}

func loadFromFile(path string, cfg *types.DiskovaConfig) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config %s: %w", path, err)
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	return nil
}

func SaveConfig(cfg *types.DiskovaConfig, path string) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}

func defaultConfig() *types.DiskovaConfig {
	return &types.DiskovaConfig{
		Agents: []types.AgentConfig{
			{
				ID:          types.AgentBuild,
				Name:        "build",
				Description: "Full-access development agent",
				Model:       "gpt-4o",
				Provider:    "openai",
				System:      "You are an AI coding assistant. Help the user write, debug, and improve code.",
				Tools:       []string{"read", "write", "edit", "glob", "grep", "bash", "ls", "lsp_diagnostics"},
				Permissions: types.PermissionConfig{
					AllowBash:    true,
					AllowWrite:   true,
					AllowEdit:    true,
					AllowDelete:  false,
					AllowNetwork: false,
					ConfirmBash:  false,
					ConfirmWrite: true,
				},
			},
			{
				ID:          types.AgentPlan,
				Name:        "plan",
				Description: "Read-only analysis agent",
				Model:       "gpt-4o",
				Provider:    "openai",
				System:      "You are a code analysis assistant. Explore and explain code. Do not make edits.",
				Tools:       []string{"read", "glob", "grep", "ls", "lsp_diagnostics"},
				Permissions: types.PermissionConfig{
					AllowBash:    false,
					AllowWrite:   false,
					AllowEdit:    false,
					AllowDelete:  false,
					AllowNetwork: false,
					ConfirmBash:  true,
					ConfirmWrite: false,
				},
			},
			{
				ID:          types.AgentExplore,
				Name:        "explore",
				Description: "Codebase exploration subagent",
				Model:       "gpt-4o-mini",
				Provider:    "openai",
				System:      "You are a code search agent. Find files and code patterns quickly.",
				Tools:       []string{"glob", "grep", "read", "ls"},
				Permissions: types.PermissionConfig{
					AllowBash:    false,
					AllowWrite:   false,
					AllowEdit:    false,
					AllowDelete:  false,
					AllowNetwork: false,
					ConfirmBash:  true,
					ConfirmWrite: false,
				},
			},
		},
		Providers: types.ProviderConfig{
			OpenAI: types.OpenAIConfig{
				BaseURL: "https://api.openai.com/v1",
			},
			Anthropic: types.AnthropicConfig{
				BaseURL: "https://api.anthropic.com",
			},
			Google: types.GoogleConfig{
				Model: "gemini-2.0-flash",
			},
			Ollama: types.OllamaConfig{
				BaseURL: "http://localhost:11434",
				Model:   "llama3",
			},
			Groq: types.GroqConfig{
				BaseURL: "https://api.groq.com/openai/v1",
			},
			Azure: types.AzureConfig{
				APIVersion: "2024-06-01",
			},
			LMStudio: types.LMStudioConfig{
				BaseURL: "http://localhost:1234/v1",
			},
		},
		Server: types.ServerConfig{
			Host: "localhost",
			Port: 4096,
		},
		Session: types.SessionConfig{
			DBPath: "~/.diskovaai/sessions.db",
		},
		UI: types.UIConfig{
			Theme: "catppuccin-mocha",
		},
	}
}

func LoadEnvOverrides(cfg *types.DiskovaConfig) {
	if v := os.Getenv("DISKOVA_OPENAI_KEY"); v != "" {
		cfg.Providers.OpenAI.APIKey = v
	}
	if v := os.Getenv("DISKOVA_ANTHROPIC_KEY"); v != "" {
		cfg.Providers.Anthropic.APIKey = v
	}
	if v := os.Getenv("DISKOVA_GOOGLE_KEY"); v != "" {
		cfg.Providers.Google.APIKey = v
	}
	if v := os.Getenv("DISKOVA_OLLAMA_URL"); v != "" {
		cfg.Providers.Ollama.BaseURL = v
	}
	if v := os.Getenv("DISKOVA_GROQ_KEY"); v != "" {
		cfg.Providers.Groq.APIKey = v
	}
	if v := os.Getenv("DISKOVA_AZURE_KEY"); v != "" {
		cfg.Providers.Azure.APIKey = v
	}
	if v := os.Getenv("DISKOVA_AZURE_URL"); v != "" {
		cfg.Providers.Azure.BaseURL = v
	}
	if v := os.Getenv("DISKOVA_BEDROCK_REGION"); v != "" {
		cfg.Providers.Bedrock.Region = v
	}
	if v := os.Getenv("DISKOVA_BEDROCK_ACCESS_KEY"); v != "" {
		cfg.Providers.Bedrock.AccessKey = v
	}
	if v := os.Getenv("DISKOVA_BEDROCK_SECRET_KEY"); v != "" {
		cfg.Providers.Bedrock.SecretKey = v
	}
	if v := os.Getenv("DISKOVA_HOST"); v != "" {
		cfg.Server.Host = v
	}
	if v := os.Getenv("DISKOVA_PORT"); v != "" {
		fmt.Sscanf(v, "%d", &cfg.Server.Port)
	}
}
