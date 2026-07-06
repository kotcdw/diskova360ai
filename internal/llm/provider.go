package llm

import (
	"fmt"

	"github.com/diskovaai/diskovaai/internal/llm/anthropic"
	"github.com/diskovaai/diskovaai/internal/llm/azure"
	"github.com/diskovaai/diskovaai/internal/llm/bedrock"
	"github.com/diskovaai/diskovaai/internal/llm/google"
	"github.com/diskovaai/diskovaai/internal/llm/groq"
	"github.com/diskovaai/diskovaai/internal/llm/dynamic"
	"github.com/diskovaai/diskovaai/internal/llm/lmstudio"
	"github.com/diskovaai/diskovaai/internal/llm/ollama"
	"github.com/diskovaai/diskovaai/internal/llm/openai"
	"github.com/diskovaai/diskovaai/pkg/types"
)

type Registry struct {
	providers map[string]types.LLMProvider
}

func NewRegistry(cfg *types.DiskovaConfig) *Registry {
	r := &Registry{
		providers: make(map[string]types.LLMProvider),
	}
	if cfg.Providers.OpenAI.APIKey != "" {
		r.providers["openai"] = openai.New(cfg.Providers.OpenAI)
	}
	if cfg.Providers.Anthropic.APIKey != "" {
		r.providers["anthropic"] = anthropic.New(cfg.Providers.Anthropic)
	}
	if cfg.Providers.Google.APIKey != "" {
		r.providers["google"] = google.New(cfg.Providers.Google)
	}
	r.providers["ollama"] = ollama.New(cfg.Providers.Ollama)
	if cfg.Providers.Groq.APIKey != "" {
		r.providers["groq"] = groq.New(cfg.Providers.Groq.APIKey, cfg.Providers.Groq.BaseURL)
	}
	if cfg.Providers.Azure.APIKey != "" && cfg.Providers.Azure.BaseURL != "" {
		r.providers["azure"] = azure.New(
			cfg.Providers.Azure.APIKey,
			cfg.Providers.Azure.BaseURL,
			cfg.Providers.Azure.Deployment,
			cfg.Providers.Azure.APIVersion,
		)
	}
	if cfg.Providers.Bedrock.AccessKey != "" && cfg.Providers.Bedrock.SecretKey != "" {
		r.providers["bedrock"] = bedrock.New(
			cfg.Providers.Bedrock.Region,
			cfg.Providers.Bedrock.ModelID,
			cfg.Providers.Bedrock.AccessKey,
			cfg.Providers.Bedrock.SecretKey,
		)
	}
	r.providers["lmstudio"] = lmstudio.New(cfg.Providers.LMStudio.BaseURL)
	for _, dc := range cfg.Providers.Dynamic {
		if dc.BaseURL != "" {
			r.providers[dc.Name] = dynamic.New(dynamic.Config{
				Name:      dc.Name,
				BaseURL:   dc.BaseURL,
				APIKey:    dc.APIKey,
				Model:     dc.Model,
				HeaderKey: dc.HeaderKey,
				HeaderVal: dc.HeaderVal,
			})
		}
	}
	return r
}

func (r *Registry) Get(name string) (types.LLMProvider, error) {
	p, ok := r.providers[name]
	if !ok {
		return nil, fmt.Errorf("unknown provider: %s (available: %v)", name, r.List())
	}
	return p, nil
}

func (r *Registry) Register(name string, provider types.LLMProvider) {
	r.providers[name] = provider
}

func (r *Registry) List() []string {
	var names []string
	for n := range r.providers {
		names = append(names, n)
	}
	return names
}
