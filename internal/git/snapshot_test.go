package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func initRepo(t *testing.T, dir string) {
	t.Helper()
	run(t, dir, "git", "init")
	run(t, dir, "git", "config", "user.email", "test@test.com")
	run(t, dir, "git", "config", "user.name", "Test")
}

func run(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestNewManagerNoRepo(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	if m.Enabled() {
		t.Error("expected disabled outside git repo")
	}
}

func TestNewManagerInRepo(t *testing.T) {
	dir := t.TempDir()
	initRepo(t, dir)
	writeFile(t, filepath.Join(dir, "test.txt"), "hello")
	run(t, dir, "git", "add", "-A")
	run(t, dir, "git", "commit", "-m", "initial")

	m := NewManager(dir)
	if !m.Enabled() {
		t.Error("expected enabled in git repo")
	}
}

func TestSnapshotBeforeClean(t *testing.T) {
	dir := t.TempDir()
	initRepo(t, dir)
	writeFile(t, filepath.Join(dir, "test.txt"), "hello")
	run(t, dir, "git", "add", "-A")
	run(t, dir, "git", "commit", "-m", "initial")

	m := NewManager(dir)
	snap, err := m.SnapshotBefore("test snap")
	if err != nil {
		t.Fatal(err)
	}
	if snap == nil {
		t.Fatal("expected snapshot")
	}
	if snap.Message != "test snap" {
		t.Errorf("expected 'test snap', got %s", snap.Message)
	}
}

func TestSnapshotBeforeDirty(t *testing.T) {
	dir := t.TempDir()
	initRepo(t, dir)
	writeFile(t, filepath.Join(dir, "test.txt"), "hello")
	run(t, dir, "git", "add", "-A")
	run(t, dir, "git", "commit", "-m", "initial")

	m := NewManager(dir)
	writeFile(t, filepath.Join(dir, "test.txt"), "modified")
	snap, err := m.SnapshotBefore("before edit")
	if err != nil {
		t.Fatal(err)
	}
	if snap == nil {
		t.Fatal("expected snapshot")
	}
}

func TestSnapshotAfterDisabled(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	snap, err := m.SnapshotAfter("test")
	if err != nil {
		t.Fatal(err)
	}
	if snap != nil {
		t.Error("expected nil when disabled")
	}
}

func TestSnapshotAfter(t *testing.T) {
	dir := t.TempDir()
	initRepo(t, dir)
	writeFile(t, filepath.Join(dir, "test.txt"), "hello")
	run(t, dir, "git", "add", "-A")
	run(t, dir, "git", "commit", "-m", "initial")

	m := NewManager(dir)
	writeFile(t, filepath.Join(dir, "test.txt"), "modified")
	snap, err := m.SnapshotAfter("after edit")
	if err != nil {
		t.Fatal(err)
	}
	if snap == nil {
		t.Fatal("expected snapshot")
	}
	if len(m.snapshots) != 1 {
		t.Errorf("expected 1 snapshot, got %d", len(m.snapshots))
	}
}

func TestUndo(t *testing.T) {
	dir := t.TempDir()
	initRepo(t, dir)
	writeFile(t, filepath.Join(dir, "test.txt"), "hello")
	run(t, dir, "git", "add", "-A")
	run(t, dir, "git", "commit", "-m", "initial")

	m := NewManager(dir)

	m.SnapshotBefore("before v2")
	writeFile(t, filepath.Join(dir, "test.txt"), "v2")
	m.SnapshotAfter("v2")

	m.SnapshotBefore("before v3")
	writeFile(t, filepath.Join(dir, "test.txt"), "v3")
	m.SnapshotAfter("v3")

	msg, err := m.Undo()
	if err != nil {
		t.Fatal(err)
	}
	if msg == "" {
		t.Fatal("expected undo message")
	}
}

func TestUndoNothing(t *testing.T) {
	dir := t.TempDir()
	initRepo(t, dir)
	m := NewManager(dir)
	_, err := m.Undo()
	if err == nil {
		t.Fatal("expected error when nothing to undo")
	}
}

func TestRedoNothing(t *testing.T) {
	dir := t.TempDir()
	initRepo(t, dir)
	m := NewManager(dir)
	_, err := m.Redo()
	if err == nil {
		t.Fatal("expected error when nothing to redo")
	}
}

func TestUndoRedoDisabled(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	_, err := m.Undo()
	if err == nil || err.Error() != "git not available" {
		t.Errorf("expected 'git not available', got %v", err)
	}
	_, err = m.Redo()
	if err == nil || err.Error() != "git not available" {
		t.Errorf("expected 'git not available', got %v", err)
	}
}

func TestHandleSlashCommands(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	_, err := m.HandleSlash("/undo")
	if err == nil {
		t.Fatal("expected error when git not available")
	}

	_, err = m.HandleSlash("/redo")
	if err == nil {
		t.Fatal("expected error when git not available")
	}

	_, err = m.HandleSlash("/unknown")
	if err == nil {
		t.Fatal("expected error for unknown command")
	}
}

func TestIsCommand(t *testing.T) {
	m := NewManager(t.TempDir())
	if !m.IsCommand("/undo") {
		t.Error("expected /undo to be a command")
	}
	if !m.IsCommand("/redo") {
		t.Error("expected /redo to be a command")
	}
	if m.IsCommand("hello") {
		t.Error("expected hello not to be a command")
	}
}

func TestStatus(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	status := m.Status()
	if status != "git not available" {
		t.Errorf("expected 'git not available', got %q", status)
	}
}

func TestNoGitRepoBehavior(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	if m.Enabled() {
		t.Error("expected not enabled without git")
	}

	snap, err := m.SnapshotBefore("test")
	if err != nil {
		t.Fatal(err)
	}
	if snap != nil {
		t.Error("expected nil snapshot when not in repo")
	}

	snap, err = m.SnapshotAfter("test")
	if err != nil {
		t.Fatal(err)
	}
	if snap != nil {
		t.Error("expected nil snapshot when not in repo")
	}
}
