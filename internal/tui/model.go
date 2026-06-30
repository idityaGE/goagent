package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/idityage/goagent/agent"
	"github.com/idityage/goagent/app"
	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/internal/tui/chat"
	"github.com/idityage/goagent/internal/tui/dialog"
	"github.com/idityage/goagent/internal/tui/styles"
	"github.com/NimbleMarkets/ntcharts/sparkline"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type OverlayKind int

const (
	OverlayNone OverlayKind = iota
	OverlayPermission
	OverlaySessions
)

type Model struct {
	session *app.CodingSession
	config  app.SessionConfig

	width  int
	height int

	chatViewport viewport.Model
	input        textarea.Model
	spinner      spinner.Model
	help         help.Model

	items []chat.Item

	running      bool
	followOutput bool

	overlay    OverlayKind
	permission *dialog.PermissionState
	sessions   *dialog.SessionPickerState

	err error

	policy    *TUIPermissionPolicy
	cancelRun context.CancelFunc
	runChan   <-chan app.RunEvent

	latencies []float64
	runStart  time.Time
}

type sessionLoadedMsg struct {
	session *app.CodingSession
	err     error
}

type sessionsListedMsg struct {
	sessions []app.SessionInfo
	err      error
}

func NewModel(sess *app.CodingSession, cfg app.SessionConfig, policy *TUIPermissionPolicy) Model {
	spin := spinner.New(spinner.WithSpinner(spinner.Line))
	
	vp := viewport.New()
	vp.SoftWrap = true

	ta := textarea.New()
	ta.Placeholder = "Ask a question or request a task..."
	ta.Focus()
	ta.SetHeight(3)

	m := Model{
		session:      sess,
		config:       cfg,
		chatViewport: vp,
		input:        ta,
		spinner:      spin,
		help:         help.New(),
		followOutput: true,
		policy:       policy,
	}

	if sess != nil {
		m.loadHistory()
	}

	return m
}

func (m *Model) loadHistory() {
	m.items = nil
	for _, msg := range m.session.Messages() {
		switch msg.Role {
		case core.RoleUser:
			m.items = append(m.items, &chat.UserItem{Text: msg.Content})
		case core.RoleAssistant:
			if msg.Content != "" {
				m.items = append(m.items, &chat.AssistantItem{Text: msg.Content})
			}
			for _, tc := range msg.ToolCalls {
				m.items = append(m.items, &chat.ToolItem{
					ID:       tc.ID,
					Name:     tc.Name,
					Command:  getToolCommand(tc),
					Finished: true,
					Success:  true,
				})
			}
		case core.RoleTool:
			found := false
			for _, item := range m.items {
				if ti, ok := item.(*chat.ToolItem); ok && ti.ID == msg.ToolCallID {
					ti.Finished = true
					ti.Success = msg.OK
					ti.Result = msg.Content
					found = true
					break
				}
			}
			if !found {
				m.items = append(m.items, &chat.ToolItem{
					ID:       msg.ToolCallID,
					Name:     msg.Name,
					Finished: true,
					Success:  msg.OK,
					Result:   msg.Content,
				})
			}
		}
	}
	m.updateViewportContent()
}

func getToolCommand(call core.ToolCall) string {
	if call.Name == "bash" {
		cmd, _ := call.Arguments["command"].(string)
		return cmd
	}
	path, _ := call.Arguments["path"].(string)
	return path
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick}
	if m.policy != nil {
		cmds = append(cmds, waitForPermissionPrompt(m.policy.Requests()))
	}
	return tea.Batch(cmds...)
}

func waitForPermissionPrompt(ch <-chan PermissionPrompt) tea.Cmd {
	return func() tea.Msg {
		prompt, ok := <-ch
		if !ok {
			return nil
		}
		return permissionRequestMsg{
			Request: prompt.Request,
			Reply:   prompt.Reply,
		}
	}
}

func waitForRunEvent(ch <-chan app.RunEvent) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		if ev.Done {
			return runDoneMsg{Err: ev.Err}
		}
		if ev.AgentEvent != nil {
			return agentEventMsg{Event: *ev.AgentEvent}
		}
		return nil
	}
}

func loadSessionCmd(cfg app.SessionConfig) tea.Cmd {
	return func() tea.Msg {
		sess, err := app.Load(context.Background(), cfg)
		return sessionLoadedMsg{session: sess, err: err}
	}
}

func listSessionsCmd(home string) tea.Cmd {
	return func() tea.Msg {
		list, err := app.ListSessions(context.Background(), home)
		return sessionsListedMsg{sessions: list, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		if m.overlay == OverlayNone {
			clickLine := msg.Y - m.chatViewport.YPosition + m.chatViewport.YOffset()
			item := m.itemAtLine(clickLine)
			if item != nil {
				if ti, ok := item.(*chat.ThinkingItem); ok {
					ti.Collapsed = !ti.Collapsed
					m.updateViewportContent()
				} else if tItem, ok := item.(*chat.ToolItem); ok {
					tItem.Collapsed = !tItem.Collapsed
					m.updateViewportContent()
				}
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		headerHeight := 2
		footerHeight := 5
		vh := m.height - headerHeight - footerHeight
		if vh < 5 {
			vh = 5
		}
		m.chatViewport.SetWidth(m.width)
		m.chatViewport.SetHeight(vh)
		m.input.SetWidth(m.width)
		m.updateViewportContent()

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)

	case permissionRequestMsg:
		m.overlay = OverlayPermission
		m.permission = dialog.NewPermissionState(msg.Request, msg.Reply)

	case agentEventMsg:
		m.handleAgentEvent(msg.Event)
		m.updateViewportContent()
		if m.running && m.runChan != nil {
			cmds = append(cmds, waitForRunEvent(m.runChan))
		}

	case runDoneMsg:
		m.running = false
		m.runChan = nil
		if !m.runStart.IsZero() {
			m.latencies = append(m.latencies, time.Since(m.runStart).Seconds())
		}
		if msg.Err != nil && msg.Err != context.Canceled {
			m.items = append(m.items, &chat.ErrorItem{Text: msg.Err.Error()})
		}
		m.updateViewportContent()

	case sessionLoadedMsg:
		if msg.err == nil {
			m.session = msg.session
			m.loadHistory()
		} else {
			m.err = msg.err
		}

	case sessionsListedMsg:
		if msg.err == nil && m.sessions != nil {
			m.sessions.Sessions = msg.sessions
		}

	case tea.KeyPressMsg:
		// 1. Handle overlay keys first
		if m.overlay == OverlayPermission && m.permission != nil {
			switch msg.String() {
			case "a":
				m.permission.Reply <- string(DecisionAllowOnce)
				m.overlay = OverlayNone
				m.permission = nil
				if m.policy != nil {
					cmds = append(cmds, waitForPermissionPrompt(m.policy.Requests()))
				}
			case "s":
				m.permission.Reply <- string(DecisionAllowSession)
				m.overlay = OverlayNone
				m.permission = nil
				if m.policy != nil {
					cmds = append(cmds, waitForPermissionPrompt(m.policy.Requests()))
				}
			case "d", "esc":
				m.permission.Reply <- string(DecisionDeny)
				m.overlay = OverlayNone
				m.permission = nil
				if m.policy != nil {
					cmds = append(cmds, waitForPermissionPrompt(m.policy.Requests()))
				}
			}
			return m, tea.Batch(cmds...)
		}

		if m.overlay == OverlaySessions && m.sessions != nil {
			switch msg.String() {
			case "up", "k":
				if m.sessions.Cursor > 0 {
					m.sessions.Cursor--
				}
			case "down", "j":
				if m.sessions.Cursor < len(m.sessions.Sessions)-1 {
					m.sessions.Cursor++
				}
			case "n":
				m.overlay = OverlayNone
				m.sessions = nil
				m.config.SessionID = ""
				m.config.SessionPath = ""
				cmds = append(cmds, loadSessionCmd(m.config))
			case "enter":
				if len(m.sessions.Sessions) > 0 {
					sel := m.sessions.Sessions[m.sessions.Cursor]
					m.config.SessionID = sel.ID
					m.config.SessionPath = sel.SessionPath
					m.overlay = OverlayNone
					m.sessions = nil
					cmds = append(cmds, loadSessionCmd(m.config))
				}
			case "esc", "ctrl+s":
				m.overlay = OverlayNone
				m.sessions = nil
			}
			return m, tea.Batch(cmds...)
		}

		// 2. Normal keys
		switch {
		case key.Matches(msg, Keys.Quit):
			if !m.running {
				return m, tea.Quit
			} else {
				if m.cancelRun != nil {
					m.cancelRun()
				}
			}

		case key.Matches(msg, Keys.Sessions):
			if !m.running {
				m.overlay = OverlaySessions
				m.sessions = dialog.NewSessionPickerState()
				cmds = append(cmds, listSessionsCmd(m.config.Home))
			}

		case key.Matches(msg, Keys.Clear):
			m.items = nil
			m.updateViewportContent()

		case key.Matches(msg, Keys.ScrollUp):
			m.chatViewport.ScrollUp(3)
			m.followOutput = false

		case key.Matches(msg, Keys.ScrollDn):
			m.chatViewport.ScrollDown(3)
			if m.chatViewport.AtBottom() {
				m.followOutput = true
			}

		case key.Matches(msg, Keys.End):
			m.chatViewport.GotoBottom()
			m.followOutput = true

		case msg.String() == "enter":
			if !m.running && strings.TrimSpace(m.input.Value()) != "" {
				val := m.input.Value()
				if strings.HasPrefix(val, "/") {
					m.input.SetValue("")
					cmd := m.handleSlashCommand(val)
					if cmd != nil {
						cmds = append(cmds, cmd)
					}
					return m, tea.Batch(cmds...)
				}
				m.items = append(m.items, &chat.UserItem{Text: val})
				m.input.SetValue("")
				m.followOutput = true
				m.updateViewportContent()

				runCtx, cancel := context.WithCancel(context.Background())
				m.cancelRun = cancel
				m.runStart = time.Now()
				m.running = true
				ch := m.session.PromptAsync(runCtx, val)
				m.runChan = ch

				// We also trigger wait command, spinner tick, and runDoneMsg monitor
				cmds = append(cmds, waitForRunEvent(ch), m.spinner.Tick)

			}

		case key.Matches(msg, Keys.Newline):
			m.input.InsertString("\n")

		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) handleAgentEvent(ev agent.Event) {
	switch ev.Type {
	case agent.EventMessageDelta:
		m.appendAssistantDelta(ev.Delta)
	case agent.EventThinkingDelta:
		m.appendThinkingDelta(ev.Delta)
	case agent.EventMessageEnd:
		// Done
	case agent.EventToolExecutionStart:
		m.items = append(m.items, &chat.ToolItem{
			ID:      ev.ToolCall.ID,
			Name:    ev.ToolCall.Name,
			Command: getToolCommand(ev.ToolCall),
			Running: true,
		})
	case agent.EventToolExecutionEnd:
		m.updateToolCard(ev.Result)
	case agent.EventError:
		m.items = append(m.items, &chat.ErrorItem{
			Text: ev.Text,
		})
	}
}

func (m *Model) appendAssistantDelta(delta string) {
	if len(m.items) == 0 {
		m.items = append(m.items, &chat.AssistantItem{Text: delta})
		return
	}
	last := m.items[len(m.items)-1]
	if ai, ok := last.(*chat.AssistantItem); ok {
		ai.Text += delta
	} else {
		m.items = append(m.items, &chat.AssistantItem{Text: delta})
	}
}

func (m *Model) appendThinkingDelta(delta string) {
	if len(m.items) == 0 {
		m.items = append(m.items, &chat.ThinkingItem{Text: delta})
		return
	}
	last := m.items[len(m.items)-1]
	if ti, ok := last.(*chat.ThinkingItem); ok {
		ti.Text += delta
	} else {
		m.items = append(m.items, &chat.ThinkingItem{Text: delta})
	}
}

func (m *Model) updateToolCard(res core.ToolResult) {
	for i := len(m.items) - 1; i >= 0; i-- {
		item := m.items[i]
		if ti, ok := item.(*chat.ToolItem); ok && ti.ID == res.ToolCallID {
			ti.Running = false
			ti.Finished = true
			ti.Success = res.OK
			ti.Result = res.Content
			return
		}
	}
}

func (m *Model) updateViewportContent() {
	content := chat.RenderTranscript(m.items, m.width)
	m.chatViewport.SetContent(content)
	if m.followOutput {
		m.chatViewport.GotoBottom()
	}
}

func (m Model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion

	// 1. Build normal view layout
	var statusStr string
	if m.running {
		statusStr = m.spinner.View() + " " + styles.StatusActive.Render("running")
	} else {
		statusStr = styles.StatusIdle.Render("idle")
	}

	sessionID := "new"
	providerName := m.config.ProviderName
	modelName := m.config.Model
	if m.session != nil {
		info := m.session.Info()
		sessionID = info.ID
		providerName = info.Provider
		modelName = info.Model
	}

	var latencyStr string
	if len(m.latencies) > 0 {
		sl := sparkline.New(10, 1)
		sl.PushAll(m.latencies)
		sl.DrawColumnsOnly()
		latencyStr = " │ Latency: " + strings.ReplaceAll(sl.View(), "\n", "")
	}

	header := styles.HeaderStyle.Render(fmt.Sprintf("goagent │ %s │ %s (%s) │ status: %s%s", sessionID, modelName, providerName, statusStr, latencyStr))
	
	// Main viewport
	viewportStr := m.chatViewport.View()

	// Footer input
	inputBorderColor := styles.InputIdleBorder
	if m.input.Focused() {
		inputBorderColor = styles.InputActiveBorder
	}
	inputBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(inputBorderColor).
		Width(m.width - 2).
		Render(m.input.View())

	// Footer help
	var helpStr string
	if m.running {
		helpStr = "[ctrl+c] Cancel current run"
	} else {
		helpStr = "[enter] Submit   [ctrl+j] Newline   [ctrl+s] Sessions   [ctrl+c] Quit"
	}
	helpView := styles.HelpStyle.Render(helpStr)

	mainLayout := header + "\n" + viewportStr + "\n" + inputBox + "\n" + helpView

	// 2. Render overlays if active
	if m.overlay == OverlayPermission && m.permission != nil {
		overlayStr := m.permission.Render(m.width, m.height)
		mainLayout = lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, overlayStr)
	} else if m.overlay == OverlaySessions && m.sessions != nil {
		overlayStr := m.sessions.Render(m.width, m.height)
		mainLayout = lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, overlayStr)
	}

	v.SetContent(mainLayout)
	return v
}

func (m *Model) itemAtLine(lineIndex int) chat.Item {
	currentLine := 0
	for _, item := range m.items {
		rendered := item.Render(m.chatViewport.Width())
		itemLines := len(strings.Split(rendered, "\n"))
		if lineIndex >= currentLine && lineIndex < currentLine+itemLines {
			return item
		}
		currentLine += itemLines + 1
	}
	return nil
}

func (m *Model) handleSlashCommand(cmd string) tea.Cmd {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return nil
	}

	switch parts[0] {
	case "/compact":
		anyCollapsed := false
		for _, item := range m.items {
			if ti, ok := item.(*chat.ThinkingItem); ok {
				if !ti.Collapsed {
					anyCollapsed = true
					break
				}
			}
			if tItem, ok := item.(*chat.ToolItem); ok {
				if !tItem.Collapsed {
					anyCollapsed = true
					break
				}
			}
		}
		for _, item := range m.items {
			if ti, ok := item.(*chat.ThinkingItem); ok {
				ti.Collapsed = anyCollapsed
			}
			if tItem, ok := item.(*chat.ToolItem); ok {
				tItem.Collapsed = anyCollapsed
			}
		}
		m.items = append(m.items, &chat.AssistantItem{
			Text: fmt.Sprintf("All thinking and tool items are now compact: %v", anyCollapsed),
		})
		m.updateViewportContent()
		return nil

	case "/sessions":
		m.overlay = OverlaySessions
		m.sessions = dialog.NewSessionPickerState()
		return listSessionsCmd(m.config.Home)

	case "/model":
		if len(parts) < 2 {
			m.items = append(m.items, &chat.AssistantItem{
				Text: fmt.Sprintf("Current model: `%s` (%s)", m.config.Model, m.config.ProviderName),
			})
			m.updateViewportContent()
			return nil
		}
		modelArg := parts[1]
		prov := m.config.ProviderName
		mod := modelArg
		if idx := strings.Index(modelArg, "/"); idx != -1 {
			prov = modelArg[:idx]
			mod = modelArg[idx+1:]
		}
		m.config.ProviderName = prov
		m.config.Model = mod
		m.items = append(m.items, &chat.AssistantItem{
			Text: fmt.Sprintf("Switching to model `%s` using provider `%s`...", mod, prov),
		})
		m.updateViewportContent()
		return loadSessionCmd(m.config)

	case "/permissions":
		var sb strings.Builder
		sb.WriteString("Active permission decisions:\n")
		if m.policy == nil || len(m.policy.cache) == 0 {
			sb.WriteString("- No active session permissions cached.")
		} else {
			m.policy.mu.Lock()
			for key, allowed := range m.policy.cache {
				status := "Allowed"
				if !allowed {
					status = "Denied"
				}
				sb.WriteString(fmt.Sprintf("- %s %s: %s\n", key.Action, key.Target, status))
			}
			m.policy.mu.Unlock()
		}
		m.items = append(m.items, &chat.AssistantItem{Text: sb.String()})
		m.updateViewportContent()
		return nil

	default:
		m.items = append(m.items, &chat.ErrorItem{
			Text: fmt.Sprintf("Unknown command: %s. Supported: /compact, /sessions, /model, /permissions", parts[0]),
		})
		m.updateViewportContent()
		return nil
	}
}
