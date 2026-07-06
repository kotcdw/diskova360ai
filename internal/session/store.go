// Package session provides a SQLite-backed session store for
// persisting conversations with message history and metadata.
package session

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/diskovaai/diskovaai/pkg/types"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func NewStore(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS sessions (
			id TEXT PRIMARY KEY,
			agent_id TEXT NOT NULL,
			model TEXT NOT NULL,
			provider TEXT NOT NULL,
			project TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			metadata TEXT NOT NULL DEFAULT '{}'
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			role TEXT NOT NULL,
			content TEXT NOT NULL DEFAULT '',
			tool_calls TEXT NOT NULL DEFAULT '[]',
			tool_id TEXT NOT NULL DEFAULT '',
			tool_name TEXT NOT NULL DEFAULT '',
			metadata TEXT NOT NULL DEFAULT '{}',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_session ON messages(session_id)`,
	}
	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	s.db.Exec(`ALTER TABLE sessions ADD COLUMN user_id TEXT NOT NULL DEFAULT ''`)
	return nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) CreateSession(session *types.Session) error {
	meta := "{}"
	if session.Metadata != nil {
		b, _ := json.Marshal(session.Metadata)
		meta = string(b)
	}
	_, err := s.db.Exec(
		`INSERT INTO sessions (id, agent_id, model, provider, project, user_id, created_at, updated_at, metadata) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		session.ID, session.AgentID, session.Model, session.Provider, session.Project, session.UserID, session.CreatedAt, session.UpdatedAt, meta,
	)
	return err
}

func (s *Store) GetSession(id string) (*types.Session, error) {
	var sess types.Session
	var meta string
	err := s.db.QueryRow(
		`SELECT id, agent_id, model, provider, project, user_id, created_at, updated_at, metadata FROM sessions WHERE id = ?`, id,
	).Scan(&sess.ID, &sess.AgentID, &sess.Model, &sess.Provider, &sess.Project, &sess.UserID, &sess.CreatedAt, &sess.UpdatedAt, &meta)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("session not found: %s", id)
		}
		return nil, err
	}
	if meta != "" && meta != "{}" {
		json.Unmarshal([]byte(meta), &sess.Metadata)
	}
	msgs, err := s.GetMessages(id)
	if err != nil {
		return nil, err
	}
	sess.Messages = msgs
	return &sess, nil
}

func (s *Store) ListSessions(limit, offset int) ([]*types.Session, error) {
	return s.listSessions("", limit, offset)
}

func (s *Store) ListSessionsByUser(userID string, limit, offset int) ([]*types.Session, error) {
	return s.listSessions(userID, limit, offset)
}

func (s *Store) listSessions(userID string, limit, offset int) ([]*types.Session, error) {
	var rows *sql.Rows
	var err error
	if userID == "" {
		rows, err = s.db.Query(
			`SELECT id, agent_id, model, provider, project, user_id, created_at, updated_at FROM sessions ORDER BY updated_at DESC LIMIT ? OFFSET ?`,
			limit, offset,
		)
	} else {
		rows, err = s.db.Query(
			`SELECT id, agent_id, model, provider, project, user_id, created_at, updated_at FROM sessions WHERE user_id = ? ORDER BY updated_at DESC LIMIT ? OFFSET ?`,
			userID, limit, offset,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []*types.Session
	for rows.Next() {
		var sess types.Session
		if err := rows.Scan(&sess.ID, &sess.AgentID, &sess.Model, &sess.Provider, &sess.Project, &sess.UserID, &sess.CreatedAt, &sess.UpdatedAt); err != nil {
			return nil, err
		}
		sessions = append(sessions, &sess)
	}
	return sessions, nil
}

func (s *Store) DeleteSession(id string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE id = ?`, id)
	return err
}

func (s *Store) AddMessage(sessionID string, msg *types.Message) error {
	tc, _ := json.Marshal(msg.ToolCalls)
	meta := "{}"
	if msg.Metadata != nil {
		meta = string(msg.Metadata)
	}
	_, err := s.db.Exec(
		`INSERT INTO messages (id, session_id, role, content, tool_calls, tool_id, tool_name, metadata, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		msg.ID, sessionID, msg.Role, msg.Content, string(tc), msg.ToolID, msg.ToolName, meta, msg.CreatedAt,
	)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE sessions SET updated_at = ? WHERE id = ?`, time.Now(), sessionID)
	return err
}

func (s *Store) GetMessages(sessionID string) ([]types.Message, error) {
	rows, err := s.db.Query(
		`SELECT id, role, content, tool_calls, tool_id, tool_name, metadata, created_at FROM messages WHERE session_id = ? ORDER BY created_at ASC`,
		sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var msgs []types.Message
	for rows.Next() {
		var msg types.Message
		var tc, meta string
		if err := rows.Scan(&msg.ID, &msg.Role, &msg.Content, &tc, &msg.ToolID, &msg.ToolName, &meta, &msg.CreatedAt); err != nil {
			return nil, err
		}
		if tc != "" && tc != "[]" {
			json.Unmarshal([]byte(tc), &msg.ToolCalls)
		}
		if meta != "" && meta != "{}" {
			msg.Metadata = json.RawMessage(meta)
		}
		msgs = append(msgs, msg)
	}
	return msgs, nil
}

func (s *Store) ClearMessages(sessionID string) error {
	_, err := s.db.Exec(`DELETE FROM messages WHERE session_id = ?`, sessionID)
	return err
}
