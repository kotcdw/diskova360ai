package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type RulesLoader struct {
	workDir string
}

func NewRulesLoader(workDir string) *RulesLoader {
	return &RulesLoader{workDir: workDir}
}

func (r *RulesLoader) Load() string {
	paths := []string{
		filepath.Join(r.workDir, "AGENTS.md"),
		filepath.Join(r.workDir, ".github/AGENTS.md"),
		filepath.Join(r.workDir, ".diskovaai", "AGENTS.md"),
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err == nil {
			content := strings.TrimSpace(string(data))
			if content != "" {
				return fmt.Sprintf("Project rules (%s):\n%s", p, content)
			}
		}
	}
	parent := filepath.Dir(r.workDir)
	if parent != r.workDir {
		parentRules := &RulesLoader{workDir: parent}
		return parentRules.Load()
	}
	return ""
}

func (r *RulesLoader) LoadAll() string {
	var rules []string
	dir := r.workDir
	for {
		p := filepath.Join(dir, "AGENTS.md")
		data, err := os.ReadFile(p)
		if err == nil && strings.TrimSpace(string(data)) != "" {
			rules = append([]string{fmt.Sprintf("Rules from %s:\n%s", p, string(data))}, rules...)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return strings.Join(rules, "\n\n")
}
