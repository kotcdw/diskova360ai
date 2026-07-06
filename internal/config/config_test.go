package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestDefaultConfig(t *testing.T) {
	cfg := defaultConfig()
	if cfg == nil {
		t.Fatal("defaultConfig returned nil")
	}
	if len(cfg.Agents) != 3 {
		t.Errorf("expected 3 agents, got %d", len(cfg.Agents))
	}
	if cfg.Server.Port != 4096 {
		t.Errorf("expected port 4096, got %d", cfg.Server.Port)
	}
}

func TestDefaultConfigHasBuildAgent(t *testing.T) {
	cfg := defaultConfig()
	found := false
	for _, a := range cfg.Agents {
		if a.ID == types.AgentBuild {
			found = true
			if !a.Permissions.AllowBash {
				t.Error("build agent should allow bash")
			}
			if !a.Permissions.AllowWrite {
				t.Error("build agent should allow write")
			}
		}
	}
	if !found {
		t.Error("build agent not found in default config")
	}
}

func TestDefaultConfigHasPlanAgent(t *testing.T) {
	cfg := defaultConfig()
	found := false
	for _, a := range cfg.Agents {
		if a.ID == types.AgentPlan {
			found = true
			if a.Permissions.AllowBash {
				t.Error("plan agent should not allow bash")
			}
			if a.Permissions.AllowWrite {
				t.Error("plan agent should not allow write")
			}
		}
	}
	if !found {
		t.Error("plan agent not found in default config")
	}
}

func TestSaveAndLoadConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test_config.json")

	cfg := defaultConfig()
	cfg.Server.Port = 9999

	if err := SaveConfig(cfg, path); err != nil {
		t.Fatalf("save error: %v", err)
	}

	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if loaded.Server.Port != 9999 {
		t.Errorf("expected port 9999, got %d", loaded.Server.Port)
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	os.Setenv("DISKOVA_OPENAI_KEY", "sk-test")
	os.Setenv("DISKOVA_PORT", "5555")
	defer os.Unsetenv("DISKOVA_OPENAI_KEY")
	defer os.Unsetenv("DISKOVA_PORT")

	cfg := defaultConfig()
	LoadEnvOverrides(cfg)

	if cfg.Providers.OpenAI.APIKey != "sk-test" {
		t.Errorf("expected sk-test, got %s", cfg.Providers.OpenAI.APIKey)
	}
	if cfg.Server.Port != 5555 {
		t.Errorf("expected port 5555, got %d", cfg.Server.Port)
	}
}

func TestLoadEnvOverridesOllama(t *testing.T) {
	os.Setenv("DISKOVA_OLLAMA_URL", "http://ollama:11434")
	defer os.Unsetenv("DISKOVA_OLLAMA_URL")

	cfg := defaultConfig()
	LoadEnvOverrides(cfg)

	if cfg.Providers.Ollama.BaseURL != "http://ollama:11434" {
		t.Errorf("expected http://ollama:11434, got %s", cfg.Providers.Ollama.BaseURL)
	}
}
