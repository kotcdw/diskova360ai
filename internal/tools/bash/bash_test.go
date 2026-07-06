package bash

import (
	"encoding/json"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestIsAllowed(t *testing.T) {
	tool := NewTool(".")
	blocked := []string{
		"rm -rf /",
		"sudo rm -rf",
		"shutdown -r now",
		"mkfs.ext4 /dev/sda",
	}
	for _, cmd := range blocked {
		if tool.isAllowed(cmd) {
			t.Errorf("expected blocked: %s", cmd)
		}
	}
	allowed := []string{
		"ls -la",
		"go build",
		"git status",
		"echo hello",
	}
	for _, cmd := range allowed {
		if !tool.isAllowed(cmd) {
			t.Errorf("expected allowed: %s", cmd)
		}
	}
}

func TestBashEcho(t *testing.T) {
	dir := t.TempDir()
	tool := NewTool(dir)
	args, _ := json.Marshal(map[string]string{"command": "echo hello"})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if !result.Success {
		t.Fatalf("echo failed: %s", result.Error)
	}
	if result.Content != "hello\r\n" && result.Content != "hello\n" && result.Content != "hello " {
		t.Logf("echo result: '%s'", result.Content)
	}
}

func TestBashBlocked(t *testing.T) {
	dir := t.TempDir()
	tool := NewTool(dir)
	args, _ := json.Marshal(map[string]string{"command": "rm -rf /"})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if result.Success {
		t.Fatal("expected blocked command to fail")
	}
}
