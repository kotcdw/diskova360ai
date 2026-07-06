package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/diskovaai/diskovaai/internal/agent"
	"github.com/diskovaai/diskovaai/internal/git"
	"github.com/diskovaai/diskovaai/internal/session"
	"github.com/diskovaai/diskovaai/internal/skills"
	"github.com/diskovaai/diskovaai/internal/token"
	"github.com/diskovaai/diskovaai/pkg/types"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type sessionMsg struct {
	session *types.Session
}

type streamMsg struct {
	event types.StreamEvent
}

type slashResultMsg struct {
	content string
}

type errMsg struct {
	err error
}

type doneMsg struct{}

type sessionsListMsg struct {
	sessions []*types.Session
}

type Model struct {
	agentMgr       *agent.Manager
	sessionStore   *session.Store
	gitMgr         *git.Manager
	skillsMgr      *skills.Manager
	tokenCounter   *token.Counter
	currentSession *types.Session
	allSessions    []*types.Session
	agents         []types.AgentConfig
	currentAgentIdx int
	sessionListIdx  int

	viewport       viewport.Model
	spinner        spinner.Model
	loading        bool
	input          []rune
	cursorPos      int

	messages           []string
	showSessionList    bool
	showDiff           bool
	diffContent        string
	sessionRenameActive bool
	sessionRenameBuffer []rune

	width     int
	height    int
	program   *tea.Program
	lastDiff  string
}

func New(mgr *agent.Manager, store *session.Store, gm *git.Manager, sm *skills.Manager, tc *token.Counter) *Model {
	s := spinner.New()
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	s.Spinner = spinner.Dot

	agents := mgr.ListAgents()

	return &Model{
		agentMgr:        mgr,
		sessionStore:    store,
		gitMgr:          gm,
		skillsMgr:       sm,
		tokenCounter:    tc,
		agents:          agents,
		currentAgentIdx: 0,
		spinner:         s,
		loading:         false,
		input:           []rune{},
		messages:        []string{},
	}
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.loadSessions())
}

func (m *Model) loadSessions() tea.Cmd {
	return func() tea.Msg {
		sessions, err := m.sessionStore.ListSessions(50, 0)
		if err != nil {
			return errMsg{err: err}
		}
		return sessionsListMsg{sessions: sessions}
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.viewport = viewport.New(msg.Width, msg.Height-6)
		m.viewport.Style = lipgloss.NewStyle().PaddingLeft(1)
		return m, nil

	case sessionsListMsg:
		m.allSessions = msg.sessions
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "enter":
			if m.loading {
				return m, nil
			}
			if m.showSessionList {
				if m.sessionListIdx >= 0 && m.sessionListIdx < len(m.allSessions) {
					return m, m.switchToSession(m.allSessions[m.sessionListIdx].ID)
				}
				return m, nil
			}
			input := strings.TrimSpace(string(m.input))
			if input == "" {
				return m, nil
			}
			m.input = []rune{}
			m.cursorPos = 0
			if strings.HasPrefix(input, "/") {
				return m, m.handleSlash(input)
			}
			m.loading = true
			return m, m.startChat(input)
		case "tab":
			if !m.loading && !m.showSessionList {
				m.currentAgentIdx = (m.currentAgentIdx + 1) % len(m.agents)
				m.addMessage("system", fmt.Sprintf("Switched to %s agent", m.agents[m.currentAgentIdx].Name))
			}
			return m, nil
		case "up", "k":
			if m.showSessionList && m.sessionListIdx > 0 {
				m.sessionListIdx--
			}
			return m, nil
		case "down", "j":
			if m.showSessionList && m.sessionListIdx < len(m.allSessions)-1 {
				m.sessionListIdx++
			}
			return m, nil
		case "esc":
			if m.sessionRenameActive {
				m.sessionRenameActive = false
				m.sessionRenameBuffer = nil
				return m, nil
			}
			m.showSessionList = false
			m.showDiff = false
			return m, nil
		case "ctrl+n":
			if !m.loading {
				m.currentSession = nil
				m.messages = nil
				m.input = []rune{}
				m.cursorPos = 0
				m.viewport.SetContent("")
				m.addMessage("system", "New session created. Type a message to start.")
				return m, nil
			}
			return m, nil
		case "ctrl+d":
			if !m.loading && m.currentSession != nil {
				id := m.currentSession.ID
				m.sessionStore.DeleteSession(id)
				for i, s := range m.allSessions {
					if s.ID == id {
						m.allSessions = append(m.allSessions[:i], m.allSessions[i+1:]...)
						break
					}
				}
				m.currentSession = nil
				m.messages = nil
				m.viewport.SetContent("")
				m.addMessage("system", "Session deleted.")
			}
			return m, nil
		case "ctrl+s":
			if m.sessionRenameActive {
				m.sessionRenameActive = false
				m.sessionRenameBuffer = nil
				return m, nil
			}
			if !m.showSessionList {
				m.showSessionList = true
				m.sessionListIdx = 0
				return m, m.loadSessions()
			}
			m.showSessionList = false
			return m, nil
	case "backspace":
		if m.sessionRenameActive {
			if len(m.sessionRenameBuffer) > 0 {
				m.sessionRenameBuffer = m.sessionRenameBuffer[:len(m.sessionRenameBuffer)-1]
			}
			return m, nil
		}
		if !m.showSessionList && m.cursorPos > 0 {
			m.input = append(m.input[:m.cursorPos-1], m.input[m.cursorPos:]...)
			m.cursorPos--
		}
		return m, nil
	case "delete":
		if !m.showSessionList && !m.showDiff && m.cursorPos < len(m.input) {
			m.input = append(m.input[:m.cursorPos], m.input[m.cursorPos+1:]...)
		}
		return m, nil
		case "left":
			if m.cursorPos > 0 {
				m.cursorPos--
			}
			return m, nil
		case "right":
			if m.cursorPos < len(m.input) {
				m.cursorPos++
			}
			return m, nil
		case "home":
			m.cursorPos = 0
			return m, nil
		case "end":
			m.cursorPos = len(m.input)
			return m, nil
		default:
			if m.showSessionList {
				switch msg.String() {
				case "r":
					if m.sessionListIdx >= 0 && m.sessionListIdx < len(m.allSessions) {
						m.sessionRenameActive = true
						sess := m.allSessions[m.sessionListIdx]
						m.sessionRenameBuffer = []rune(sess.AgentID)
					}
					return m, nil
				case "d":
					if m.sessionListIdx >= 0 && m.sessionListIdx < len(m.allSessions) {
						id := m.allSessions[m.sessionListIdx].ID
						m.sessionStore.DeleteSession(id)
						m.allSessions = append(m.allSessions[:m.sessionListIdx], m.allSessions[m.sessionListIdx+1:]...)
						if m.sessionListIdx >= len(m.allSessions) {
							m.sessionListIdx = len(m.allSessions) - 1
						}
						if m.currentSession != nil && m.currentSession.ID == id {
							m.currentSession = nil
							m.messages = nil
						}
					}
					return m, nil
				case "enter":
					if m.sessionRenameActive {
						rename := strings.TrimSpace(string(m.sessionRenameBuffer))
						if rename != "" && m.sessionListIdx >= 0 && m.sessionListIdx < len(m.allSessions) {
							m.allSessions[m.sessionListIdx].AgentID = rename
						}
						m.sessionRenameActive = false
						m.sessionRenameBuffer = nil
						return m, nil
					}
				case "backspace":
					if m.sessionRenameActive && len(m.sessionRenameBuffer) > 0 {
						m.sessionRenameBuffer = m.sessionRenameBuffer[:len(m.sessionRenameBuffer)-1]
					}
					return m, nil
				default:
					if m.sessionRenameActive && len(msg.String()) == 1 {
						m.sessionRenameBuffer = append(m.sessionRenameBuffer, rune(msg.String()[0]))
						return m, nil
					}
				}
				return m, nil
			}
			if !m.showDiff {
				if len(msg.String()) == 1 {
					char := rune(msg.String()[0])
					m.input = append(m.input[:m.cursorPos], append([]rune{char}, m.input[m.cursorPos:]...)...)
					m.cursorPos++
				}
			}
			return m, nil
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case sessionMsg:
		m.currentSession = msg.session
		m.messages = nil
		for _, msg := range msg.session.Messages {
			m.addMessage(string(msg.Role), msg.Content)
		}
		m.viewport.SetContent(strings.Join(m.messages, "\n"))
		m.viewport.GotoBottom()
		return m, nil

	case slashResultMsg:
		m.addMessage("system", msg.content)
		m.viewport.SetContent(strings.Join(m.messages, "\n"))
		m.viewport.GotoBottom()
		return m, nil

	case streamMsg:
		event := msg.event
		switch event.Type {
		case types.EventMessage:
			last := ""
			if len(m.messages) > 0 {
				last = m.messages[len(m.messages)-1]
			}
			if strings.HasPrefix(last, "assistant: ") {
				m.messages[len(m.messages)-1] = last + event.Content
			} else {
				m.addMessage("assistant", event.Content)
			}
		case types.EventToolCall:
			m.addMessage("tool", fmt.Sprintf("Running tool: %+v", event.Data))
		case types.EventToolResult:
			content := event.Content
			if isDiffContent(content) {
				m.addDiffContent(content)
			} else if len(content) > 200 {
				m.addMessage("system", fmt.Sprintf("Tool result: %s", content[:200]+"..."))
			} else {
				m.addMessage("system", fmt.Sprintf("Tool result: %s", content))
			}
		case types.EventError:
			m.addMessage("error", event.Error)
			m.loading = false
		case types.EventDone:
			m.loading = false
		}
		m.viewport.SetContent(strings.Join(m.messages, "\n"))
		m.viewport.GotoBottom()
		return m, nil

	case errMsg:
		m.addMessage("error", msg.err.Error())
		m.loading = false
		return m, nil

	case doneMsg:
		m.loading = false
		return m, nil
	}

	return m, nil
}

func (m *Model) switchToSession(id string) tea.Cmd {
	m.showSessionList = false
	return func() tea.Msg {
		sess, err := m.sessionStore.GetSession(id)
		if err != nil {
			return errMsg{err: err}
		}
		m.currentSession = sess
		return sessionMsg{session: sess}
	}
}

func (m *Model) handleSlash(input string) tea.Cmd {
	parts := strings.Fields(input)
	cmd := parts[0]

	switch cmd {
	case "/undo":
		if m.gitMgr != nil {
			msg, err := m.gitMgr.Undo()
			if err != nil {
				return func() tea.Msg { return errMsg{err: err} }
			}
			return func() tea.Msg { return slashResultMsg{content: msg} }
		}
		return func() tea.Msg { return slashResultMsg{content: "Git not available"} }

	case "/redo":
		if m.gitMgr != nil {
			msg, err := m.gitMgr.Redo()
			if err != nil {
				return func() tea.Msg { return errMsg{err: err} }
			}
			return func() tea.Msg { return slashResultMsg{content: msg} }
		}
		return func() tea.Msg { return slashResultMsg{content: "Git not available"} }

	case "/clear":
		m.messages = nil
		m.viewport.SetContent("")
		return func() tea.Msg { return slashResultMsg{content: "Cleared chat"} }

	case "/model":
		agent := m.agents[m.currentAgentIdx]
		msg := fmt.Sprintf("Current agent: %s | Model: %s | Provider: %s", agent.Name, agent.Model, agent.Provider)
		if len(parts) > 1 && parts[1] != "" {
			agent.Model = parts[1]
			if m.currentSession != nil {
				m.currentSession.Model = parts[1]
			}
			msg = fmt.Sprintf("Switched model to %s", parts[1])
		}
		return func() tea.Msg { return slashResultMsg{content: msg} }

	case "/provider":
		agent := m.agents[m.currentAgentIdx]
		msg := fmt.Sprintf("Current provider: %s", agent.Provider)
		if len(parts) > 1 && parts[1] != "" {
			agent.Provider = parts[1]
			if m.currentSession != nil {
				m.currentSession.Provider = parts[1]
			}
			msg = fmt.Sprintf("Switched provider to %s", parts[1])
		}
		return func() tea.Msg { return slashResultMsg{content: msg} }

	case "/tokens":
		if m.currentSession != nil && m.tokenCounter != nil {
			usage := m.tokenCounter.GetUsage(m.currentSession.ID)
			if usage != nil {
				return func() tea.Msg { return slashResultMsg{content: m.tokenCounter.FormatUsage(m.currentSession.ID)} }
			}
		}
		return func() tea.Msg { return slashResultMsg{content: "No token data yet"} }

	case "/sessions":
		return m.loadSessions()

	case "/session":
		if m.currentSession != nil {
			info := fmt.Sprintf("Session: %s | Agent: %s | Model: %s | Provider: %s | Messages: %d",
				m.currentSession.ID, m.currentSession.AgentID, m.currentSession.Model, m.currentSession.Provider, len(m.currentSession.Messages))
			return func() tea.Msg { return slashResultMsg{content: info} }
		}
		return func() tea.Msg { return slashResultMsg{content: "No active session"} }

	case "/diff":
		if m.lastDiff != "" {
			m.showDiff = true
			m.diffContent = m.lastDiff
			return func() tea.Msg { return slashResultMsg{content: "Showing last diff. Press Esc to close."} }
		}
		return func() tea.Msg { return slashResultMsg{content: "No diff available"} }

	case "/help":
		help := `Available commands:
  /model <name>    - Show or switch model
  /provider <name> - Show or switch provider
  /session         - Show current session info
  /tokens          - Show token usage and cost for current session
  /sessions        - Show session list (or Ctrl+S)
  /undo            - Undo last agent changes (git)
  /redo            - Redo last undone changes (git)
  /clear           - Clear chat history
  /diff            - Show last tool diff in full view
  /help            - Show this help

  Tab              - Switch agent
  Ctrl+N           - New session
  Ctrl+D           - Delete current session
  Ctrl+S           - Toggle session list
  ↑↓               - Navigate session list
  Enter            - Select session from list
  Esc              - Close session list / diff view
  Home             - Start of input line
  End              - End of input line
  Delete           - Forward delete character`
		return func() tea.Msg { return slashResultMsg{content: help} }

	default:
		if m.skillsMgr != nil {
			result, err := m.skillsMgr.SlashHandler(cmd)
			if err == nil {
				return func() tea.Msg { return slashResultMsg{content: result} }
			}
		}
		return func() tea.Msg { return slashResultMsg{content: fmt.Sprintf("Unknown: %s. Type /help", cmd)} }
	}
}

func (m *Model) startChat(input string) tea.Cmd {
	currentAgent := m.agents[m.currentAgentIdx]

	if m.currentSession == nil {
		sess := &types.Session{
			ID:        fmt.Sprintf("sess-%d", time.Now().UnixNano()),
			AgentID:   string(currentAgent.ID),
			Model:     currentAgent.Model,
			Provider:  currentAgent.Provider,
			Project:   ".",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		if err := m.sessionStore.CreateSession(sess); err != nil {
			return func() tea.Msg { return errMsg{err: fmt.Errorf("create session: %w", err)} }
		}
		m.currentSession = sess
		m.allSessions = append([]*types.Session{sess}, m.allSessions...)
	}

	agt, ok := m.agentMgr.GetAgent(currentAgent.ID)
	if !ok {
		return func() tea.Msg { return errMsg{err: fmt.Errorf("agent %s not found", currentAgent.ID)} }
	}

	m.addMessage("user", input)

	if m.tokenCounter != nil {
		estTokens := token.EstimateMessageTokens(m.currentSession.Messages)
		m.tokenCounter.TrackInput(m.currentSession.ID, currentAgent.Model, estTokens)
	}

	eventCh := make(chan types.StreamEvent, 100)

	if m.gitMgr != nil && m.gitMgr.Enabled() {
		m.gitMgr.SnapshotBefore(input)
	}

	go agt.Run(nil, m.currentSession, input, eventCh)

	go func() {
		for event := range eventCh {
			if m.program != nil {
				m.program.Send(streamMsg{event: event})
			}
		}
		if m.gitMgr != nil && m.gitMgr.Enabled() {
			m.gitMgr.SnapshotAfter(input)
		}
		if m.tokenCounter != nil && m.currentSession != nil {
			lastMsg := m.currentSession.Messages[len(m.currentSession.Messages)-1]
			outTokens := token.EstimateTokens(lastMsg.Content)
			m.tokenCounter.TrackOutput(m.currentSession.ID, currentAgent.Model, outTokens)
		}
		if m.program != nil {
			m.program.Send(doneMsg{})
		}
	}()

	return nil
}

func (m *Model) addMessage(role, content string) {
	prefix := ""
	switch role {
	case "user":
		prefix = "You: "
	case "assistant":
		prefix = "Assistant: "
	case "system":
		prefix = "◆ "
	case "tool":
		prefix = "⚡ "
	case "error":
		prefix = "✗ "
	}
	m.messages = append(m.messages, prefix+content)
}

func (m *Model) View() string {
	var b strings.Builder

	if m.showSessionList {
		m.renderSessionList(&b)
		return b.String()
	}

	if m.showDiff {
		b.WriteString(m.diffContent)
		b.WriteString("\n\nPress Esc to return")
		return b.String()
	}

	b.WriteString(m.viewport.View())
	b.WriteString("\n")

	agents := make([]string, len(m.agents))
	for i, a := range m.agents {
		if i == m.currentAgentIdx {
			agents[i] = fmt.Sprintf("[%s]", a.Name)
		} else {
			agents[i] = fmt.Sprintf(" %s ", a.Name)
		}
	}
	modelInfo := ""
	if len(m.agents) > m.currentAgentIdx {
		a := m.agents[m.currentAgentIdx]
		modelInfo = fmt.Sprintf(" %s:%s", a.Provider, a.Model)
	}
	sessionInfo := ""
	if m.currentSession != nil {
		sid := m.currentSession.ID
		if len(sid) > 12 {
			sid = sid[:12]
		}
		sessionInfo = fmt.Sprintf(" sess:%s", sid)
	}
	usageInfo := ""
	if m.currentSession != nil && m.tokenCounter != nil {
		usage := m.tokenCounter.GetUsage(m.currentSession.ID)
		if usage != nil {
			usageInfo = fmt.Sprintf(" $%.4f", usage.Cost)
		}
	}
	statusLine := fmt.Sprintf(" %s%s%s%s | Tab:switch /help | Ctrl+N:new Ctrl+D:del Ctrl+S:list | q:quit",
		strings.Join(agents, " "), modelInfo, sessionInfo, usageInfo)
	b.WriteString(lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Render(statusLine))
	b.WriteString("\n")

	inputStr := string(m.input)
	cursor := " "
	if !m.loading {
		cursor = "▎"
	}
	prompt := "> "
	before := prompt + inputStr[:m.cursorPos]
	after := inputStr[m.cursorPos:]
	b.WriteString(before + cursor + after)

	return b.String()
}

func (m *Model) renderSessionList(b *strings.Builder) {
	b.WriteString(lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("205")).
		Render(" Sessions "))
	if m.sessionRenameActive {
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("240")).
			Render(" (rename: type name, Enter to confirm, Esc to cancel)"))
	}
	b.WriteString("\n")

	total := len(m.allSessions)
	if total == 0 {
		b.WriteString("\n  No sessions yet. Start a chat to create one.")
		return
	}

	availHeight := m.height - 6
	if availHeight < 3 {
		availHeight = 3
	}
	start := 0
	if m.sessionListIdx >= availHeight {
		start = m.sessionListIdx - availHeight + 1
	}
	end := start + availHeight
	if end > total {
		end = total
	}
	if start > 0 {
		b.WriteString(fmt.Sprintf("\n  ... %d more above\n", start))
	} else {
		b.WriteString("\n")
	}

	for i := start; i < end; i++ {
		sess := m.allSessions[i]
		prefix := "  "
		if i == m.sessionListIdx {
			prefix = "> "
		}
		active := ""
		if m.currentSession != nil && sess.ID == m.currentSession.ID {
			active = " *"
		}
		timeStr := sess.CreatedAt.Format("15:04 PM")
		name := sess.AgentID
		if m.sessionRenameActive && i == m.sessionListIdx {
			name = string(m.sessionRenameBuffer) + "▎"
		}
		line := fmt.Sprintf("%s%s%s  %s  %s:%s", prefix, timeStr, active, name, sess.Provider, sess.Model)
		if i == m.sessionListIdx {
			b.WriteString(lipgloss.NewStyle().
				Foreground(lipgloss.Color("205")).
				Render(line))
		} else if active != "" {
			b.WriteString(lipgloss.NewStyle().
				Foreground(lipgloss.Color("228")).
				Render(line))
		} else {
			b.WriteString(line)
		}
		b.WriteString("\n")
	}

	remaining := total - end
	if remaining > 0 {
		b.WriteString(fmt.Sprintf("  ... %d more below\n", remaining))
	}
	b.WriteString("\n↑↓ navigate · Enter select · r rename · d delete · Esc close")
}

var (
	diffAddedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	diffRemovedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	diffHeaderStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
)

func isDiffContent(s string) bool {
	lines := strings.Split(s, "\n")
	hasHunk := false
	hasAddRemove := false
	for _, line := range lines {
		if strings.HasPrefix(line, "@@") {
			hasHunk = true
		}
		if strings.HasPrefix(line, "+") && len(line) > 1 && line[1] != '+' {
			hasAddRemove = true
		}
		if strings.HasPrefix(line, "-") && len(line) > 1 && line[1] != '-' {
			hasAddRemove = true
		}
	}
	return hasHunk || hasAddRemove
}

func (m *Model) addDiffContent(content string) {
	m.lastDiff = content
	lines := strings.Split(content, "\n")
	var rendered strings.Builder
	rendered.WriteString("┌─ Diff ─────────────────────\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "@@") {
			rendered.WriteString(diffHeaderStyle.Render("│" + line))
		} else if strings.HasPrefix(line, "+") && len(line) > 1 && line[1] != '+' {
			rendered.WriteString(diffAddedStyle.Render("│" + line))
		} else if strings.HasPrefix(line, "-") && len(line) > 1 && line[1] != '-' {
			rendered.WriteString(diffRemovedStyle.Render("│" + line))
		} else {
			rendered.WriteString("│ " + line)
		}
		rendered.WriteString("\n")
	}
	rendered.WriteString("└──────────────────────────")
	m.messages = append(m.messages, rendered.String())
}

func Run(mgr *agent.Manager, store *session.Store, gitMgr *git.Manager, skillsMgr *skills.Manager, tokenCounter *token.Counter) error {
	m := New(mgr, store, gitMgr, skillsMgr, tokenCounter)
	p := tea.NewProgram(m, tea.WithAltScreen())
	m.program = p
	_, err := p.Run()
	return err
}
