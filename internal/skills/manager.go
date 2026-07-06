package skills

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type Skill interface {
	Name() string
	Description() string
	Execute(args map[string]interface{}) (string, error)
}

type Manager struct {
	mu      sync.RWMutex
	skills  map[string]Skill
	dir     string
}

func NewManager(dir string) *Manager {
	return &Manager{
		skills: make(map[string]Skill),
		dir:    dir,
	}
}

func (m *Manager) LoadAll() error {
	if m.dir == "" {
		return nil
	}
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if entry.IsDir() {
			m.loadSkillDir(filepath.Join(m.dir, entry.Name()))
		}
	}
	return nil
}

func (m *Manager) loadSkillDir(dir string) {
	skillFile := filepath.Join(dir, "skill.json")
	data, err := os.ReadFile(skillFile)
	if err != nil {
		return
	}
	var def struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Prompt      string `json:"prompt"`
		Commands    []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Command     string `json:"command"`
		} `json:"commands"`
		Tools []types.ToolDefinition `json:"tools"`
	}
	json.Unmarshal(data, &def)
	if def.Name == "" {
		return
	}
	m.mu.Lock()
	m.skills[def.Name] = &staticSkill{
		name:        def.Name,
		description: def.Description,
		prompt:      def.Prompt,
	}
	m.mu.Unlock()
}

func (m *Manager) Register(name string, skill Skill) {
	m.mu.Lock()
	m.skills[name] = skill
	m.mu.Unlock()
}

func (m *Manager) Get(name string) (Skill, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.skills[name]
	return s, ok
}

func (m *Manager) List() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var names []string
	for n := range m.skills {
		names = append(names, n)
	}
	return names
}

func (m *Manager) SlashHandler(cmd string) (string, error) {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return "", fmt.Errorf("empty command")
	}
	name := strings.TrimPrefix(parts[0], "/")
	skill, ok := m.Get(name)
	if !ok {
		return "", fmt.Errorf("unknown skill: %s", name)
	}
	args := make(map[string]interface{})
	for i := 1; i < len(parts); i++ {
		kv := strings.SplitN(parts[i], "=", 2)
		if len(kv) == 2 {
			args[kv[0]] = kv[1]
		}
	}
	return skill.Execute(args)
}

type staticSkill struct {
	name        string
	description string
	prompt      string
}

func (s *staticSkill) Name() string        { return s.name }
func (s *staticSkill) Description() string { return s.description }
func (s *staticSkill) Execute(args map[string]interface{}) (string, error) {
	return s.prompt, nil
}

type GoPlugin struct {
	name        string
	description string
	execFn      func(args map[string]interface{}) (string, error)
}

func NewGoPlugin(name, desc string, fn func(args map[string]interface{}) (string, error)) *GoPlugin {
	return &GoPlugin{name: name, description: desc, execFn: fn}
}
func (p *GoPlugin) Name() string                           { return p.name }
func (p *GoPlugin) Description() string                    { return p.description }
func (p *GoPlugin) Execute(args map[string]interface{}) (string, error) {
	if p.execFn == nil {
		return "", fmt.Errorf("plugin %s has no execute function", p.name)
	}
	return p.execFn(args)
}

var _ Skill = (*GoPlugin)(nil)
var _ Skill = (*staticSkill)(nil)
