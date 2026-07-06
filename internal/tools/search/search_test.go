package search

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestGlobTool(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a"), 0644)
	os.WriteFile(filepath.Join(dir, "b.go"), []byte("package b"), 0644)
	os.WriteFile(filepath.Join(dir, "c.txt"), []byte("text"), 0644)

	tool := NewGlobTool(dir)
	args, _ := json.Marshal(map[string]string{"pattern": "*.go"})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if !result.Success {
		t.Fatalf("glob failed: %s", result.Error)
	}
	if len(result.Content) == 0 {
		t.Fatal("expected matches")
	}
}

func TestGrepTool(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("hello world\nfoo bar"), 0644)
	os.WriteFile(filepath.Join(dir, "b.go"), []byte("goodbye world\n"), 0644)

	tool := NewGrepTool(dir)
	args, _ := json.Marshal(map[string]string{"pattern": "hello"})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if !result.Success {
		t.Fatalf("grep failed: %s", result.Error)
	}
	if len(result.Content) == 0 {
		t.Fatal("expected match for hello")
	}
}

func TestGrepNoMatch(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("hello"), 0644)
	tool := NewGrepTool(dir)
	args, _ := json.Marshal(map[string]string{"pattern": "zzzz"})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if !result.Success {
		t.Fatalf("grep failed: %s", result.Error)
	}
}
