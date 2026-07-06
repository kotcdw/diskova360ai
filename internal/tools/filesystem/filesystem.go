package filesystem

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type ReadTool struct {
	workDir string
}

func NewReadTool(workDir string) *ReadTool {
	return &ReadTool{workDir: workDir}
}

func (t *ReadTool) Name() string { return "read" }

func (t *ReadTool) Definition() types.ToolDefinition {
	return types.ToolDefinition{
		Name:        "read",
		Description: "Read the contents of a file. Provide the file path relative to the workspace root.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"file_path": {"type": "string", "description": "Path to the file to read"}
			},
			"required": ["file_path"]
		}`),
	}
}

func (t *ReadTool) Execute(ctx types.ToolContext, args json.RawMessage) types.ToolResult {
	var params struct {
		FilePath string `json:"file_path"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return types.ToolResult{Success: false, Error: "invalid arguments: " + err.Error()}
	}
	fullPath := t.resolve(params.FilePath)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return types.ToolResult{Success: false, Error: err.Error()}
	}
	return types.ToolResult{Success: true, Content: string(data)}
}

func (t *ReadTool) resolve(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(t.workDir, p)
}

type WriteTool struct {
	workDir string
}

func NewWriteTool(workDir string) *WriteTool {
	return &WriteTool{workDir: workDir}
}

func (t *WriteTool) Name() string { return "write" }

func (t *WriteTool) Definition() types.ToolDefinition {
	return types.ToolDefinition{
		Name:        "write",
		Description: "Write content to a file. Creates the file if it doesn't exist, overwrites if it does.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"file_path": {"type": "string", "description": "Path to the file to write"},
				"content": {"type": "string", "description": "Content to write to the file"}
			},
			"required": ["file_path", "content"]
		}`),
	}
}

func (t *WriteTool) Execute(ctx types.ToolContext, args json.RawMessage) types.ToolResult {
	var params struct {
		FilePath string `json:"file_path"`
		Content  string `json:"content"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return types.ToolResult{Success: false, Error: "invalid arguments: " + err.Error()}
	}
	fullPath := t.resolve(params.FilePath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return types.ToolResult{Success: false, Error: err.Error()}
	}
	if err := os.WriteFile(fullPath, []byte(params.Content), 0644); err != nil {
		return types.ToolResult{Success: false, Error: err.Error()}
	}
	return types.ToolResult{Success: true, Content: fmt.Sprintf("Written %d bytes to %s", len(params.Content), params.FilePath)}
}

func (t *WriteTool) resolve(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(t.workDir, p)
}

type EditTool struct {
	workDir string
}

func NewEditTool(workDir string) *EditTool {
	return &EditTool{workDir: workDir}
}

func (t *EditTool) Name() string { return "edit" }

func (t *EditTool) Definition() types.ToolDefinition {
	return types.ToolDefinition{
		Name:        "edit",
		Description: "Edit a file by replacing old string with new string. Shows diff of changes.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"file_path": {"type": "string", "description": "Path to the file to edit"},
				"old_string": {"type": "string", "description": "Text to search for and replace"},
				"new_string": {"type": "string", "description": "New text to replace with"}
			},
			"required": ["file_path", "old_string", "new_string"]
		}`),
	}
}

func (t *EditTool) Execute(ctx types.ToolContext, args json.RawMessage) types.ToolResult {
	var params struct {
		FilePath  string `json:"file_path"`
		OldString string `json:"old_string"`
		NewString string `json:"new_string"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return types.ToolResult{Success: false, Error: "invalid arguments: " + err.Error()}
	}
	fullPath := t.resolve(params.FilePath)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return types.ToolResult{Success: false, Error: err.Error()}
	}
	content := string(data)
	if !strings.Contains(content, params.OldString) {
		return types.ToolResult{Success: false, Error: "old_string not found in file"}
	}
	newContent := strings.Replace(content, params.OldString, params.NewString, 1)
	if err := os.WriteFile(fullPath, []byte(newContent), 0644); err != nil {
		return types.ToolResult{Success: false, Error: err.Error()}
	}
	return types.ToolResult{Success: true, Content: fmt.Sprintf("Edited %s", params.FilePath)}
}

func (t *EditTool) resolve(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(t.workDir, p)
}

type LSTool struct {
	workDir string
}

func NewLSTool(workDir string) *LSTool {
	return &LSTool{workDir: workDir}
}

func (t *LSTool) Name() string { return "ls" }

func (t *LSTool) Definition() types.ToolDefinition {
	return types.ToolDefinition{
		Name:        "ls",
		Description: "List files and directories in a given path.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"path": {"type": "string", "description": "Directory path to list (default: workspace root)"}
			}
		}`),
	}
}

func (t *LSTool) Execute(ctx types.ToolContext, args json.RawMessage) types.ToolResult {
	var params struct {
		Path string `json:"path"`
	}
	json.Unmarshal(args, &params)
	if params.Path == "" {
		params.Path = "."
	}
	fullPath := t.resolve(params.Path)
	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return types.ToolResult{Success: false, Error: err.Error()}
	}
	var result strings.Builder
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			name += "/"
		}
		info, err := entry.Info()
		if err == nil {
			result.WriteString(fmt.Sprintf("%s  %d  %s\n", info.Mode().String(), info.Size(), name))
		} else {
			result.WriteString(name + "\n")
		}
	}
	return types.ToolResult{Success: true, Content: result.String()}
}

func (t *LSTool) resolve(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(t.workDir, p)
}
