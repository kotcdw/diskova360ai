// Package agent provides the agent execution loop and manager.
// Agents run LLM-based conversations with tool access, streaming
// events back to the caller. The Manager handles agent lifecycle
// and per-agent tool permissions.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/diskovaai/diskovaai/pkg/types"
	"github.com/diskovaai/diskovaai/internal/permission"
	"github.com/diskovaai/diskovaai/internal/tools"
	"github.com/diskovaai/diskovaai/internal/llm"
)

type Manager struct {
	mu         sync.RWMutex
	agents     map[types.AgentType]*Agent
	llm        *llm.Registry
	tools      *tools.Registry
	permissions *permission.Checker
	configs    map[types.AgentType]types.AgentConfig
}

type Agent struct {
	Config      types.AgentConfig
	Provider    types.LLMProvider
	Tools       *tools.Registry
	Permissions *permission.Checker
}

func NewManager(llmReg *llm.Registry, toolReg *tools.Registry, permCheck *permission.Checker, cfg *types.DiskovaConfig) *Manager {
	m := &Manager{
		agents:      make(map[types.AgentType]*Agent),
		llm:         llmReg,
		tools:       toolReg,
		permissions: permCheck,
		configs:     make(map[types.AgentType]types.AgentConfig),
	}
	for _, ac := range cfg.Agents {
		m.configs[ac.ID] = ac
		provider, err := llmReg.Get(ac.Provider)
		if err != nil {
			continue
		}
		m.agents[ac.ID] = &Agent{
			Config:      ac,
			Provider:    provider,
			Tools:       toolReg,
			Permissions: permCheck,
		}
	}
	return m
}

func (m *Manager) GetAgent(id types.AgentType) (*Agent, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.agents[id]
	return a, ok
}

func (m *Manager) ListAgents() []types.AgentConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var cfgs []types.AgentConfig
	for _, a := range m.agents {
		cfgs = append(cfgs, a.Config)
	}
	return cfgs
}

func (a *Agent) Run(ctx context.Context, session *types.Session, userMessage string, eventCh chan<- types.StreamEvent) {
	defer close(eventCh)

	msg := types.Message{
		ID:        fmt.Sprintf("msg-%d", time.Now().UnixNano()),
		Role:      types.RoleUser,
		Content:   userMessage,
		CreatedAt: time.Now(),
	}
	session.Messages = append(session.Messages, msg)

	maxIterations := 20
	for i := 0; i < maxIterations; i++ {
		select {
		case <-ctx.Done():
			eventCh <- types.StreamEvent{Type: types.EventError, Error: "cancelled"}
			return
		default:
		}

		toolDefs := a.Tools.List(a.Config.Tools)
		chatReq := types.ChatRequest{
			Model:       a.Config.Model,
			Messages:    session.Messages,
			Tools:       toolDefs,
			System:      a.Config.System,
			Stream:      true,
			MaxTokens:   4096,
			Temperature: 0.7,
		}

		stream, err := a.Provider.Chat(chatReq)
		if err != nil {
			eventCh <- types.StreamEvent{Type: types.EventError, Error: err.Error()}
			return
		}

		var assistantMsg types.Message
		assistantMsg.ID = fmt.Sprintf("msg-%d", time.Now().UnixNano())
		assistantMsg.Role = types.RoleAssistant
		assistantMsg.CreatedAt = time.Now()

	streamLoop:
		for {
			select {
			case <-ctx.Done():
				eventCh <- types.StreamEvent{Type: types.EventError, Error: "cancelled"}
				return
			case event, ok := <-stream:
				if !ok {
					break streamLoop
				}
				switch event.Type {
				case types.EventMessage:
					assistantMsg.Content += event.Content
					eventCh <- event
				case types.EventToolCall:
					tc, ok := event.Data.(types.ToolCall)
					if ok {
						assistantMsg.ToolCalls = append(assistantMsg.ToolCalls, tc)
					} else {
						data, _ := json.Marshal(event.Data)
						var tcs []types.ToolCall
						json.Unmarshal(data, &tcs)
						assistantMsg.ToolCalls = append(assistantMsg.ToolCalls, tcs...)
					}
				case types.EventError:
					eventCh <- event
					return
				case types.EventDone:
					// done
				}
			}
		}

		if assistantMsg.Content != "" || len(assistantMsg.ToolCalls) > 0 {
			session.Messages = append(session.Messages, assistantMsg)
		}

		if len(assistantMsg.ToolCalls) == 0 {
			eventCh <- types.StreamEvent{Type: types.EventDone}
			return
		}

		for _, tc := range assistantMsg.ToolCalls {
			result := a.executeToolCall(session, tc)
			toolResultEvent := types.StreamEvent{
				Type:    types.EventToolResult,
				Content: result.Content,
				Data:    result,
			}
			eventCh <- toolResultEvent

			toolMsg := types.Message{
				ID:        fmt.Sprintf("msg-%d", time.Now().UnixNano()),
				Role:      types.RoleTool,
				Content:   result.Content,
				ToolID:    tc.ID,
				ToolName:  tc.Function.Name,
				CreatedAt: time.Now(),
			}
			session.Messages = append(session.Messages, toolMsg)
		}
	}
	eventCh <- types.StreamEvent{Type: types.EventDone}
}

func (a *Agent) executeToolCall(session *types.Session, tc types.ToolCall) types.ToolResult {
	tool, ok := a.Tools.Get(tc.Function.Name)
	if !ok {
		return types.ToolResult{
			ToolID:  tc.ID,
			Success: false,
			Error:   fmt.Sprintf("unknown tool: %s", tc.Function.Name),
		}
	}

	if !a.Permissions.CanExecute(session.ID, string(a.Config.ID), tc.Function.Name) {
		return types.ToolResult{
			ToolID:  tc.ID,
			Success: false,
			Error:   fmt.Sprintf("permission denied: %s agent cannot use %s tool", a.Config.ID, tc.Function.Name),
		}
	}

	toolCtx := types.ToolContext{
		SessionID:  session.ID,
		WorkDir:    session.Project,
		Permission: a.Permissions,
	}

	return tool.Execute(toolCtx, tc.Function.Arguments)
}
