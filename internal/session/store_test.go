package session

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func setupStore(t *testing.T) *Store {
	dir := t.TempDir()
	s, err := NewStore(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestCreateAndGetSession(t *testing.T) {
	s := setupStore(t)
	now := time.Now()
	sess := &types.Session{
		ID:        "sess-1",
		AgentID:   "build",
		Model:     "gpt-4o",
		Provider:  "openai",
		Project:   "/test",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.CreateSession(sess); err != nil {
		t.Fatalf("create session: %v", err)
	}
	got, err := s.GetSession("sess-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if got.AgentID != "build" {
		t.Errorf("expected build, got %s", got.AgentID)
	}
	if got.Model != "gpt-4o" {
		t.Errorf("expected gpt-4o, got %s", got.Model)
	}
}

func TestGetNonexistentSession(t *testing.T) {
	s := setupStore(t)
	_, err := s.GetSession("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent session")
	}
}

func TestDeleteSession(t *testing.T) {
	s := setupStore(t)
	sess := &types.Session{
		ID:        "sess-del",
		AgentID:   "plan",
		Model:     "gpt-4o",
		Provider:  "openai",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	s.CreateSession(sess)
	if err := s.DeleteSession("sess-del"); err != nil {
		t.Fatalf("delete session: %v", err)
	}
	_, err := s.GetSession("sess-del")
	if err == nil {
		t.Fatal("expected error after deletion")
	}
}

func TestAddAndGetMessages(t *testing.T) {
	s := setupStore(t)
	sess := &types.Session{
		ID:        "sess-msg",
		AgentID:   "build",
		Model:     "gpt-4o",
		Provider:  "openai",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	s.CreateSession(sess)

	msg := &types.Message{
		ID:        "msg-1",
		Role:      types.RoleUser,
		Content:   "hello",
		CreatedAt: time.Now(),
	}
	if err := s.AddMessage("sess-msg", msg); err != nil {
		t.Fatalf("add message: %v", err)
	}

	msgs, err := s.GetMessages("sess-msg")
	if err != nil {
		t.Fatalf("get messages: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("expected 1 message, got %d", len(msgs))
	}
	if msgs[0].Content != "hello" {
		t.Errorf("expected hello, got %s", msgs[0].Content)
	}
}

func TestClearMessages(t *testing.T) {
	s := setupStore(t)
	sess := &types.Session{
		ID:        "sess-clear",
		AgentID:   "build",
		Model:     "gpt-4o",
		Provider:  "openai",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	s.CreateSession(sess)
	s.AddMessage("sess-clear", &types.Message{ID: "msg-1", Role: types.RoleUser, Content: "hi", CreatedAt: time.Now()})
	if err := s.ClearMessages("sess-clear"); err != nil {
		t.Fatalf("clear messages: %v", err)
	}
	msgs, _ := s.GetMessages("sess-clear")
	if len(msgs) != 0 {
		t.Errorf("expected 0 messages after clear, got %d", len(msgs))
	}
}

func TestListSessions(t *testing.T) {
	s := setupStore(t)
	for i := 0; i < 3; i++ {
		id := "sess-list-" + string(rune('0'+i))
		sess := &types.Session{
			ID:        id,
			AgentID:   "build",
			Model:     "gpt-4o",
			Provider:  "openai",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		s.CreateSession(sess)
	}
	sessions, err := s.ListSessions(10, 0)
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 3 {
		t.Errorf("expected 3 sessions, got %d", len(sessions))
	}
}
