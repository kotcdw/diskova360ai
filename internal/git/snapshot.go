// Package git provides automatic Git snapshots before/after agent
// actions and an undo/redo stack for safe file change rollback.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type Snapshot struct {
	ID        string    `json:"id"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
	Commit    string    `json:"commit"`
}

type Manager struct {
	mu         sync.Mutex
	workDir    string
	snapshots  []Snapshot
	undoStack  []int
	redoStack  []int
	currentIdx int
	enabled    bool
}

func NewManager(workDir string) *Manager {
	m := &Manager{
		workDir:   workDir,
		snapshots: make([]Snapshot, 0),
		undoStack: make([]int, 0),
		redoStack: make([]int, 0),
	}
	m.enabled = m.isRepo()
	return m
}

func (m *Manager) isRepo() bool {
	cmd := exec.Command("git", "rev-parse", "--git-dir")
	cmd.Dir = m.workDir
	return cmd.Run() == nil
}

func (m *Manager) Enabled() bool {
	return m.enabled
}

func (m *Manager) SnapshotBefore(message string) (*Snapshot, error) {
	if !m.enabled {
		return nil, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	clean, err := m.isWorkingTreeClean()
	if err != nil {
		return nil, err
	}

	if clean {
		commit := m.getHeadCommit()
		snap := &Snapshot{
			ID:        fmt.Sprintf("snap-%d", time.Now().UnixNano()),
			Message:   message,
			Timestamp: time.Now(),
			Commit:    commit,
		}
		m.currentIdx = len(m.snapshots)
		m.snapshots = append(m.snapshots, *snap)
		m.undoStack = append(m.undoStack, m.currentIdx)
		m.redoStack = nil
		return snap, nil
	}

	if err := m.stash(); err != nil {
		return nil, fmt.Errorf("stash before: %w", err)
	}

	snap := &Snapshot{
		ID:        fmt.Sprintf("snap-%d", time.Now().UnixNano()),
		Message:   message,
		Timestamp: time.Now(),
		Commit:    m.getHeadCommit(),
	}
	m.currentIdx = len(m.snapshots)
	m.snapshots = append(m.snapshots, *snap)
	m.undoStack = append(m.undoStack, m.currentIdx)
	m.redoStack = nil
	return snap, nil
}

func (m *Manager) SnapshotAfter(message string) (*Snapshot, error) {
	if !m.enabled {
		return nil, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.addAll(); err != nil {
		return nil, fmt.Errorf("add after: %w", err)
	}
	msg := "diskovaai: " + message
	if err := m.commit(msg); err != nil {
		if strings.Contains(err.Error(), "nothing to commit") {
			return nil, nil
		}
		return nil, fmt.Errorf("commit after: %w", err)
	}

	snap := &Snapshot{
		ID:        fmt.Sprintf("snap-%d", time.Now().UnixNano()),
		Message:   message,
		Timestamp: time.Now(),
		Commit:    m.getHeadCommit(),
	}
	m.snapshots = append(m.snapshots, *snap)
	return snap, nil
}

func (m *Manager) Undo() (string, error) {
	if !m.enabled {
		return "", fmt.Errorf("git not available")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.undoStack) == 0 {
		return "", fmt.Errorf("nothing to undo")
	}

	idx := m.undoStack[len(m.undoStack)-1]
	m.undoStack = m.undoStack[:len(m.undoStack)-1]

	if m.currentIdx == len(m.snapshots)-1 {
		m.redoStack = append(m.redoStack, m.currentIdx)
	}

	if idx > 0 {
		prevSnap := m.snapshots[idx-1]
		if err := m.resetToCommit(prevSnap.Commit); err != nil {
			m.undoStack = append(m.undoStack, idx)
			return "", fmt.Errorf("undo reset: %w", err)
		}
		m.currentIdx = idx - 1
		return fmt.Sprintf("undone to snapshot: %s", prevSnap.Message), nil
	}
	if err := m.resetToCommit(m.snapshots[idx].Commit); err != nil {
		m.undoStack = append(m.undoStack, idx)
		return "", fmt.Errorf("undo reset to first: %w", err)
	}
	m.currentIdx = -1
	return "undone to initial state", nil
}

func (m *Manager) Redo() (string, error) {
	if !m.enabled {
		return "", fmt.Errorf("git not available")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.redoStack) == 0 {
		return "", fmt.Errorf("nothing to redo")
	}

	idx := m.redoStack[len(m.redoStack)-1]
	m.redoStack = m.redoStack[:len(m.redoStack)-1]

	snap := m.snapshots[idx]
	if err := m.resetToCommit(snap.Commit); err != nil {
		m.redoStack = append(m.redoStack, idx)
		return "", fmt.Errorf("redo reset: %w", err)
	}
	m.currentIdx = idx
	m.undoStack = append(m.undoStack, idx)
	return fmt.Sprintf("redone to snapshot: %s", snap.Message), nil
}

func (m *Manager) Status() string {
	if !m.enabled {
		return "git not available"
	}
	cmd := exec.Command("git", "status", "--short")
	cmd.Dir = m.workDir
	out, _ := cmd.Output()
	return string(out)
}

func (m *Manager) isWorkingTreeClean() (bool, error) {
	cmd := exec.Command("git", "diff", "--quiet")
	cmd.Dir = m.workDir
	err := cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return false, nil
		}
		return false, err
	}
	cmd2 := exec.Command("git", "diff", "--cached", "--quiet")
	cmd2.Dir = m.workDir
	err2 := cmd2.Run()
	if err2 != nil {
		if exitErr, ok := err2.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return false, nil
		}
		return false, err2
	}
	return true, nil
}

func (m *Manager) getHeadCommit() string {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = m.workDir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (m *Manager) stash() error {
	cmd := exec.Command("git", "stash", "push", "-m", "diskovaai-auto-stash")
	cmd.Dir = m.workDir
	return cmd.Run()
}

func (m *Manager) addAll() error {
	var stderr bytes.Buffer
	cmd := exec.Command("git", "add", "-A")
	cmd.Dir = m.workDir
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %s", err, stderr.String())
	}
	return nil
}

func (m *Manager) commit(msg string) error {
	var stderr bytes.Buffer
	cmd := exec.Command("git", "commit", "-m", msg)
	cmd.Dir = m.workDir
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %s", err, stderr.String())
	}
	return nil
}

func (m *Manager) resetToCommit(commit string) error {
	if commit == "" {
		cmd := exec.Command("git", "checkout", "--", ".")
		cmd.Dir = m.workDir
		return cmd.Run()
	}
	var stderr bytes.Buffer
	cmd := exec.Command("git", "reset", "--hard", commit)
	cmd.Dir = m.workDir
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %s", err, stderr.String())
	}
	return nil
}

var errUsage = "Usage: /undo or /redo"

func (m *Manager) HandleSlash(cmd string) (string, error) {
	switch cmd {
	case "/undo":
		return m.Undo()
	case "/redo":
		return m.Redo()
	case "/undo\n", "/redo\n":
		return "", errors.New(errUsage)
	default:
		return "", fmt.Errorf("unknown command: %s", cmd)
	}
}

func (m *Manager) IsCommand(cmd string) bool {
	return cmd == "/undo" || cmd == "/redo"
}
