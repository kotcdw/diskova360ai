package tools

import (
	"encoding/json"
	"sync"

	"github.com/diskovaai/diskovaai/internal/tools/bash"
	"github.com/diskovaai/diskovaai/internal/tools/filesystem"
	"github.com/diskovaai/diskovaai/internal/tools/search"
	"github.com/diskovaai/diskovaai/pkg/types"
)

type Registry struct {
	mu    sync.RWMutex
	tools map[string]types.Tool
}

func NewRegistry(workDir string) *Registry {
	r := &Registry{
		tools: make(map[string]types.Tool),
	}
	r.register(filesystem.NewReadTool(workDir))
	r.register(filesystem.NewWriteTool(workDir))
	r.register(filesystem.NewEditTool(workDir))
	r.register(filesystem.NewLSTool(workDir))
	r.register(bash.NewTool(workDir))
	r.register(search.NewGlobTool(workDir))
	r.register(search.NewGrepTool(workDir))
	return r
}

func (r *Registry) register(t types.Tool) {
	r.tools[t.Name()] = t
}

func (r *Registry) Get(name string) (types.Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

func (r *Registry) List(names []string) []types.ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var defs []types.ToolDefinition
	for _, name := range names {
		if t, ok := r.tools[name]; ok {
			defs = append(defs, t.Definition())
		}
	}
	return defs
}

func (r *Registry) All() []types.ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var defs []types.ToolDefinition
	for _, t := range r.tools {
		defs = append(defs, t.Definition())
	}
	return defs
}

func (r *Registry) RegisterExternal(name string, fn func(args json.RawMessage) types.ToolResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tools[name] = &externalTool{name: name, fn: fn}
}

type externalTool struct {
	name string
	fn   func(args json.RawMessage) types.ToolResult
}

func (t *externalTool) Name() string { return t.name }
func (t *externalTool) Definition() types.ToolDefinition {
	return types.ToolDefinition{Name: t.name, Description: "External registered tool", Parameters: json.RawMessage("{}")}
}
func (t *externalTool) Execute(ctx types.ToolContext, args json.RawMessage) types.ToolResult {
	return t.fn(args)
}
