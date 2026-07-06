package bash

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type Tool struct {
	workDir string
}

func NewTool(workDir string) *Tool {
	return &Tool{workDir: workDir}
}

func (t *Tool) Name() string { return "bash" }

func (t *Tool) Definition() types.ToolDefinition {
	return types.ToolDefinition{
		Name:        "bash",
		Description: "Execute a bash command in the workspace directory. Returns stdout, stderr, and exit code.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"command": {"type": "string", "description": "The command to execute"}
			},
			"required": ["command"]
		}`),
	}
}

func (t *Tool) Execute(ctx types.ToolContext, args json.RawMessage) types.ToolResult {
	var params struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return types.ToolResult{Success: false, Error: "invalid arguments: " + err.Error()}
	}
	if !t.isAllowed(params.Command) {
		return types.ToolResult{Success: false, Error: "command not allowed for security reasons"}
	}
	var stdOut, stdErr bytes.Buffer
	cmd := exec.Command("powershell", "-Command", params.Command)
	cmd.Dir = t.workDir
	cmd.Stdout = &stdOut
	cmd.Stderr = &stdErr

	done := make(chan error, 1)
	go func() {
		done <- cmd.Run()
	}()

	var err error
	select {
	case err = <-done:
	case <-time.After(30 * time.Second):
		cmd.Process.Kill()
		err = fmt.Errorf("command timed out after 30s")
	}

	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	var result strings.Builder
	if stdOut.Len() > 0 {
		result.WriteString(stdOut.String())
	}
	if stdErr.Len() > 0 {
		if result.Len() > 0 {
			result.WriteString("\n--- stderr ---\n")
		}
		result.WriteString(stdErr.String())
	}
	if exitCode != 0 {
		result.WriteString(fmt.Sprintf("\nExit code: %d", exitCode))
	}

	return types.ToolResult{
		Success: exitCode == 0,
		Content: result.String(),
	}
}

func (t *Tool) isAllowed(cmd string) bool {
	blocked := []string{
		"rm -rf /", "rm -rf ~", "rm -rf .", "sudo",
		"shutdown", "reboot", "init 0", "init 6",
		"mkfs", "dd if=", "format ",
	}
	lower := strings.ToLower(strings.TrimSpace(cmd))
	for _, b := range blocked {
		if strings.Contains(lower, strings.ToLower(b)) {
			return false
		}
	}
	return true
}
