package filesystem

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestReadTool(t *testing.T) {
	dir := t.TempDir()
	filepath.Join(dir, "test.txt")
	os.WriteFile(filepath.Join(dir, "test.txt"), []byte("hello world"), 0644)

	tool := NewReadTool(dir)
	args, _ := json.Marshal(map[string]string{"file_path": "test.txt"})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if !result.Success {
		t.Fatalf("read failed: %s", result.Error)
	}
	if result.Content != "hello world" {
		t.Errorf("expected 'hello world', got '%s'", result.Content)
	}
}

func TestReadNonexistentFile(t *testing.T) {
	dir := t.TempDir()
	tool := NewReadTool(dir)
	args, _ := json.Marshal(map[string]string{"file_path": "nope.txt"})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if result.Success {
		t.Fatal("expected failure for nonexistent file")
	}
}

func TestWriteTool(t *testing.T) {
	dir := t.TempDir()
	tool := NewWriteTool(dir)
	args, _ := json.Marshal(map[string]string{
		"file_path": "new.txt",
		"content":   "test content",
	})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if !result.Success {
		t.Fatalf("write failed: %s", result.Error)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "new.txt"))
	if string(data) != "test content" {
		t.Errorf("expected 'test content', got '%s'", string(data))
	}
}

func TestEditTool(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "edit.txt"), []byte("hello world"), 0644)
	tool := NewEditTool(dir)
	args, _ := json.Marshal(map[string]string{
		"file_path":  "edit.txt",
		"old_string": "hello",
		"new_string": "hi",
	})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if !result.Success {
		t.Fatalf("edit failed: %s", result.Error)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "edit.txt"))
	if string(data) != "hi world" {
		t.Errorf("expected 'hi world', got '%s'", string(data))
	}
}

func TestEditNonexistent(t *testing.T) {
	dir := t.TempDir()
	tool := NewEditTool(dir)
	args, _ := json.Marshal(map[string]string{
		"file_path":  "edit.txt",
		"old_string": "hello",
		"new_string": "hi",
	})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if result.Success {
		t.Fatal("expected failure for edit on nonexistent file")
	}
}

func TestEditNoMatch(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "edit.txt"), []byte("hello world"), 0644)
	tool := NewEditTool(dir)
	args, _ := json.Marshal(map[string]string{
		"file_path":  "edit.txt",
		"old_string": "zzz",
		"new_string": "aaa",
	})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if result.Success {
		t.Fatal("expected failure when old_string not found")
	}
}

func TestLSTool(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0644)
	os.MkdirAll(filepath.Join(dir, "sub"), 0755)
	os.WriteFile(filepath.Join(dir, "sub", "b.txt"), []byte("b"), 0644)

	tool := NewLSTool(dir)
	args, _ := json.Marshal(map[string]string{"path": "."})
	result := tool.Execute(types.ToolContext{WorkDir: dir}, args)
	if !result.Success {
		t.Fatalf("ls failed: %s", result.Error)
	}
}
