package search

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type GlobTool struct {
	workDir string
}

func NewGlobTool(workDir string) *GlobTool {
	return &GlobTool{workDir: workDir}
}

func (t *GlobTool) Name() string { return "glob" }

func (t *GlobTool) Definition() types.ToolDefinition {
	return types.ToolDefinition{
		Name:        "glob",
		Description: "Find files matching a glob pattern. Uses Go's filepath.Match syntax.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"pattern": {"type": "string", "description": "Glob pattern to match (e.g. **/*.go)"}
			},
			"required": ["pattern"]
		}`),
	}
}

func (t *GlobTool) Execute(ctx types.ToolContext, args json.RawMessage) types.ToolResult {
	var params struct {
		Pattern string `json:"pattern"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return types.ToolResult{Success: false, Error: "invalid arguments: " + err.Error()}
	}
	var matches []string
	err := filepath.Walk(t.workDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		match, err := filepath.Match(params.Pattern, info.Name())
		if err != nil {
			return nil
		}
		if match {
			rel, _ := filepath.Rel(t.workDir, path)
			matches = append(matches, rel)
		}
		return nil
	})
	if err != nil {
		return types.ToolResult{Success: false, Error: err.Error()}
	}
	if len(matches) == 0 {
		return types.ToolResult{Success: true, Content: "No files found matching pattern"}
	}
	return types.ToolResult{Success: true, Content: strings.Join(matches, "\n")}
}

type GrepTool struct {
	workDir string
}

func NewGrepTool(workDir string) *GrepTool {
	return &GrepTool{workDir: workDir}
}

func (t *GrepTool) Name() string { return "grep" }

func (t *GrepTool) Definition() types.ToolDefinition {
	return types.ToolDefinition{
		Name:        "grep",
		Description: "Search for a pattern in file contents. Supports basic regex.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"pattern": {"type": "string", "description": "Pattern to search for"},
				"include": {"type": "string", "description": "File pattern to include (e.g. *.go)"}
			},
			"required": ["pattern"]
		}`),
	}
}

func (t *GrepTool) Execute(ctx types.ToolContext, args json.RawMessage) types.ToolResult {
	var params struct {
		Pattern string `json:"pattern"`
		Include string `json:"include"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return types.ToolResult{Success: false, Error: "invalid arguments: " + err.Error()}
	}
	var results []string
	err := filepath.Walk(t.workDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if params.Include != "" {
			match, _ := filepath.Match(params.Include, info.Name())
			if !match {
				return nil
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if strings.Contains(line, params.Pattern) {
				rel, _ := filepath.Rel(t.workDir, path)
				results = append(results, rel+":"+string(rune(i+1))+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		return types.ToolResult{Success: false, Error: err.Error()}
	}
	if len(results) == 0 {
		return types.ToolResult{Success: true, Content: "No matches found"}
	}
	return types.ToolResult{Success: true, Content: strings.Join(results, "\n")}
}
