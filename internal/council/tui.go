package council

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// tuiPhase tracks overall TUI lifecycle.
type tuiPhase int

const (
	phaseRunning  tuiPhase = iota
	phaseFinished
)

// agentState tracks an individual agent's progress.
type agentState int

const (
	agentPending  agentState = iota
	agentThinking
	agentDone
	agentFailed
)

// agentInfo holds per-agent state within the current stage.
type agentInfo struct {
	name      string
	state     agentState
	response  string
	spinner   spinner.Model
	startedAt time.Time
	duration  time.Duration // frozen on AgentDone
}

// stageRecord stores a completed stage for display.
type stageRecord struct {
	name      string
	responses []Response
}

// Model is the main bubbletea model for the council TUI.
type Model struct {
	cfg    Config
	events <-chan CouncilEvent
	phase  tuiPhase
	err    error

	startedAt time.Time

	currentStage    string
	stageIndex      int
	totalStages     int
	completedStages []stageRecord

	agents     map[string]*agentInfo
	agentOrder []string
	streamBufs map[string]*strings.Builder

	viewport   viewport.Model
	width      int
	height     int
	ready      bool
	transcript *Transcript
}

// Messages used by the TUI.

type councilEventMsg struct{ event CouncilEvent }
type councilChannelClosedMsg struct{}
type councilResultMsg struct {
	transcript *Transcript
	err        error
}
type tickMsg time.Time

// NewModel creates a new TUI model for a council session.
func NewModel(cfg Config, events <-chan CouncilEvent) Model {
	total := 3 // council mode: 3 stages
	if cfg.Mode == ModeDebate {
		total = cfg.MaxRounds + 1 // round 0 + N debate rounds
	}

	return Model{
		cfg:         cfg,
		events:      events,
		phase:       phaseRunning,
		startedAt:   time.Now(),
		totalStages: total,
		agents:      make(map[string]*agentInfo),
		streamBufs:  make(map[string]*strings.Builder),
	}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.waitForEvent(),
		m.tickCmd(),
	)
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		headerHeight := 6
		footerHeight := 3
		vpHeight := m.height - headerHeight - footerHeight
		if vpHeight < 1 {
			vpHeight = 1
		}
		if !m.ready {
			m.viewport = viewport.New(m.width, vpHeight)
			m.viewport.SetContent(m.renderBody())
			m.ready = true
		} else {
			m.viewport.Width = m.width
			m.viewport.Height = vpHeight
			m.viewport.SetContent(m.renderBody())
		}

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "j", "down":
			m.viewport.LineDown(1)
		case "k", "up":
			m.viewport.LineUp(1)
		case "pgdown", "f":
			m.viewport.HalfViewDown()
		case "pgup", "b":
			m.viewport.HalfViewUp()
		case "G":
			m.viewport.GotoBottom()
		case "g":
			m.viewport.GotoTop()
		}

	case councilEventMsg:
		m.handleCouncilEvent(msg.event)
		if m.ready {
			m.viewport.SetContent(m.renderBody())
			// Auto-scroll to bottom while running.
			if m.phase == phaseRunning {
				m.viewport.GotoBottom()
			}
		}
		cmds = append(cmds, m.waitForEvent())

	case councilChannelClosedMsg:
		// Event channel drained; nothing more to do from events.

	case councilResultMsg:
		m.transcript = msg.transcript
		if msg.err != nil {
			m.err = msg.err
		}
		m.phase = phaseFinished
		if m.ready {
			m.viewport.SetContent(m.renderBody())
			m.viewport.GotoBottom()
		}

	case tickMsg:
		if m.ready {
			m.viewport.SetContent(m.renderBody())
		}
		if m.phase == phaseRunning {
			cmds = append(cmds, m.tickCmd())
		}

	case spinner.TickMsg:
		for name, ai := range m.agents {
			if ai.state == agentThinking {
				var cmd tea.Cmd
				ai.spinner, cmd = ai.spinner.Update(msg)
				m.agents[name] = ai
				cmds = append(cmds, cmd)
			}
		}
	}

	return m, tea.Batch(cmds...)
}

// View implements tea.Model.
func (m Model) View() string {
	if !m.ready {
		return "  Initializing...\n"
	}
	return m.renderHeader() + m.viewport.View() + m.renderFooter()
}

// handleCouncilEvent processes a single council event into model state.
func (m *Model) handleCouncilEvent(ev CouncilEvent) {
	switch ev.Kind {
	case StageStart:
		// Archive current stage if we have agents.
		if m.currentStage != "" && len(m.agents) > 0 {
			m.archiveCurrentStage()
		}
		m.currentStage = ev.Stage
		m.stageIndex++
		m.agents = make(map[string]*agentInfo)
		m.agentOrder = nil
		m.streamBufs = make(map[string]*strings.Builder)

	case AgentStart:
		s := spinner.New()
		s.Spinner = spinner.Dot
		s.Style = lipgloss.NewStyle().Foreground(agentColor(ev.Agent))
		m.agents[ev.Agent] = &agentInfo{
			name:      ev.Agent,
			state:     agentThinking,
			spinner:   s,
			startedAt: time.Now(),
		}
		m.agentOrder = append(m.agentOrder, ev.Agent)
		m.streamBufs[ev.Agent] = &strings.Builder{}

	case AgentText:
		if buf, ok := m.streamBufs[ev.Agent]; ok {
			buf.WriteString(ev.Text)
		}

	case AgentDone:
		ai, ok := m.agents[ev.Agent]
		if !ok {
			return
		}
		// Freeze the timer.
		if !ai.startedAt.IsZero() {
			ai.duration = time.Since(ai.startedAt)
		}
		if ev.Response != nil && ev.Response.OK() {
			ai.state = agentDone
			ai.response = ev.Response.Content
		} else {
			ai.state = agentFailed
			if ev.Response != nil {
				ai.response = ev.Response.Error
			}
		}

	case StageDone:
		m.archiveCurrentStage()
		m.currentStage = ""
		m.agents = make(map[string]*agentInfo)
		m.agentOrder = nil
		m.streamBufs = make(map[string]*strings.Builder)

	case CouncilDone:
		m.phase = phaseFinished
		if ev.Error != nil {
			m.err = ev.Error
		}
	}
}

// archiveCurrentStage saves the current stage agents into completedStages.
func (m *Model) archiveCurrentStage() {
	var responses []Response
	for _, name := range m.agentOrder {
		ai, ok := m.agents[name]
		if !ok {
			continue
		}
		content := ai.response
		// Use streamed text if response is empty but we have a buffer.
		if content == "" {
			if buf, ok := m.streamBufs[name]; ok && buf.Len() > 0 {
				content = buf.String()
			}
		}
		r := Response{
			Agent:    name,
			Stage:    m.currentStage,
			Content:  content,
			Duration: ai.duration,
		}
		if ai.state == agentFailed {
			r.Error = ai.response
			r.Content = ""
		}
		responses = append(responses, r)
	}
	m.completedStages = append(m.completedStages, stageRecord{
		name:      m.currentStage,
		responses: responses,
	})
}

// renderHeader returns the pinned top header.
func (m Model) renderHeader() string {
	var sb strings.Builder

	title := lipgloss.NewStyle().Foreground(lipgloss.Color("#A78BFA")).Bold(true).Render("  hedgehog")
	tagline := ui.Muted.Render(" — Remote AI Agent Orchestrator")
	sb.WriteString(title + tagline + "\n")

	badge := CouncilBadge.Render(" COUNCIL ")
	agentList := strings.Join(m.cfg.Agents, ", ")
	sb.WriteString(fmt.Sprintf("   %s  Mode: %s  Agents: %s\n", badge, m.cfg.Mode, agentList))

	if m.cfg.Mode == ModeCouncil {
		sb.WriteString(fmt.Sprintf("             Chairman: %s  Topic: %q\n", m.cfg.Chairman, truncateTopic(m.cfg.Topic, 40)))
	} else {
		sb.WriteString(fmt.Sprintf("             MaxRounds: %d  Topic: %q\n", m.cfg.MaxRounds, truncateTopic(m.cfg.Topic, 40)))
	}

	elapsed := formatDuration(time.Since(m.startedAt))
	stage := m.currentStage
	if stage == "" {
		stage = "Starting..."
	}
	idx := m.stageIndex
	if idx < 1 {
		idx = 1
	}
	sb.WriteString(fmt.Sprintf("  Stage %d of %d: %s", idx, m.totalStages, stage))
	sb.WriteString(ui.Dim.Render(fmt.Sprintf("  Elapsed: %s", elapsed)))
	sb.WriteString("\n")

	sep := ui.Dim.Render(strings.Repeat("─", max(m.width, 40)))
	sb.WriteString(sep + "\n")

	return sb.String()
}

// renderBody builds the scrollable body content.
func (m Model) renderBody() string {
	var sb strings.Builder

	// Render completed stages.
	for _, st := range m.completedStages {
		sb.WriteString(RenderStageHeader(st.name))
		sb.WriteString("\n")
		isSynthesis := strings.Contains(st.name, "Synthesis")
		for _, resp := range st.responses {
			if isSynthesis {
				sb.WriteString(RenderSynthesis(resp))
			} else {
				sb.WriteString(RenderAgentResponse(resp))
			}
			sb.WriteString("\n")
		}
	}

	// Render current stage (if running).
	if m.phase == phaseRunning && m.currentStage != "" {
		// Only show header if not already archived.
		alreadyArchived := false
		for _, st := range m.completedStages {
			if st.name == m.currentStage {
				alreadyArchived = true
				break
			}
		}
		if !alreadyArchived {
			sb.WriteString(RenderStageHeader(m.currentStage))
			sb.WriteString("\n")

			// Show streaming box for chairman synthesis (single agent stage).
			if strings.Contains(m.currentStage, "Synthesis") && len(m.agentOrder) == 1 {
				agent := m.agentOrder[0]
				if buf, ok := m.streamBufs[agent]; ok && buf.Len() > 0 {
					sb.WriteString(m.renderStreamingBox(agent, buf.String()))
					sb.WriteString("\n")
				}
			}

			// Show agent status rows.
			sb.WriteString(m.renderAgentStatusRows())
		}
	}

	// Summary when finished.
	if m.phase == phaseFinished {
		sb.WriteString("\n")
		if m.err != nil {
			sb.WriteString(ui.Error.Render("  Council failed: " + m.err.Error()))
			sb.WriteString("\n")
		} else if m.transcript != nil {
			sb.WriteString(RenderCouncilSummary(m.transcript))
		} else {
			sb.WriteString(ui.Success.Render("  Council complete."))
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

// renderAgentStatusRows renders a line for each agent in the current stage.
func (m Model) renderAgentStatusRows() string {
	var sb strings.Builder
	for _, name := range m.agentOrder {
		ai, ok := m.agents[name]
		if !ok {
			continue
		}
		agentStyled := ui.AgentStyle(name).Render(name)

		switch ai.state {
		case agentThinking:
			elapsed := ""
			if !ai.startedAt.IsZero() {
				elapsed = fmt.Sprintf("(%s)", formatDuration(time.Since(ai.startedAt)))
			}
			sb.WriteString(fmt.Sprintf("    %s %s  thinking...  %s\n",
				ai.spinner.View(), agentStyled, ui.Dim.Render(elapsed)))
			// Show live text preview.
			if buf, ok := m.streamBufs[name]; ok && buf.Len() > 0 {
				preview := lastLines(buf.String(), 2)
				for _, line := range preview {
					sb.WriteString(fmt.Sprintf("      %s\n", ui.Dim.Render("▸ "+line)))
				}
			}
		case agentDone:
			dur := fmt.Sprintf("(%s)", formatDuration(ai.duration))
			sb.WriteString(fmt.Sprintf("    %s %s  done  %s\n",
				ui.Success.Render("✓"), agentStyled, ui.Dim.Render(dur)))
		case agentFailed:
			dur := fmt.Sprintf("(%s)", formatDuration(ai.duration))
			sb.WriteString(fmt.Sprintf("    %s %s  failed  %s\n",
				ui.Error.Render("✗"), agentStyled, ui.Dim.Render(dur)))
		case agentPending:
			sb.WriteString(fmt.Sprintf("    %s %s  pending\n",
				ui.Muted.Render("○"), agentStyled))
		}
	}
	return sb.String()
}

// renderStreamingBox renders the live chairman streaming output.
func (m Model) renderStreamingBox(agent, content string) string {
	header := ChairmanBadge.Render(" CHAIRMAN: "+agent+" ") +
		ui.Dim.Render("  streaming...")

	box := lipgloss.NewStyle().
		BorderStyle(lipgloss.DoubleBorder()).
		BorderForeground(ChairmanColor).
		Padding(0, 2).
		MarginTop(1).
		Render(header + "\n\n" + content)

	return box
}

// renderFooter returns the pinned bottom footer.
func (m Model) renderFooter() string {
	sep := ui.Dim.Render(strings.Repeat("─", max(m.width, 40)))
	keys := ui.Muted.Render("  ↑↓/jk scroll  q quit")
	progress := ui.Dim.Render(fmt.Sprintf("%d/%d stages", m.stageIndex, m.totalStages))

	// Right-align the progress indicator.
	gap := m.width - lipgloss.Width(keys) - lipgloss.Width(progress) - 2
	if gap < 2 {
		gap = 2
	}

	status := ""
	if m.phase == phaseFinished {
		status = ui.Success.Render("  Done — press q to exit")
	}

	return sep + "\n" + keys + strings.Repeat(" ", gap) + progress + "\n" + status
}

// waitForEvent returns a tea.Cmd that reads the next event from the channel.
func (m Model) waitForEvent() tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-m.events
		if !ok {
			return councilChannelClosedMsg{}
		}
		return councilEventMsg{event: ev}
	}
}

// tickCmd returns a tea.Cmd that sends a tick after 1 second.
func (m Model) tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// RunTUI creates a tea.Program with alt-screen and runs the council in a
// background goroutine. It returns the transcript when the TUI exits.
func RunTUI(ctx context.Context, c *Council, cfg Config) (*Transcript, error) {
	model := NewModel(cfg, c.Events())

	p := tea.NewProgram(model, tea.WithAltScreen())

	var transcript *Transcript
	var runErr error

	// Run the council in the background.
	go func() {
		t, err := c.Run(ctx)
		p.Send(councilResultMsg{transcript: t, err: err})
		transcript = t
		runErr = err
	}()

	if _, err := p.Run(); err != nil {
		return nil, fmt.Errorf("TUI error: %w", err)
	}

	if runErr != nil {
		return transcript, runErr
	}
	return transcript, nil
}

// agentColor returns the lipgloss.Color for a given agent name.
func agentColor(name string) lipgloss.Color {
	switch name {
	case "claude":
		return ui.ClaudeColor
	case "codex":
		return ui.CodexColor
	case "gemini":
		return ui.GeminiColor
	default:
		return ui.PrimaryColor
	}
}

// lastLines returns the last n non-empty lines from s, truncated to 70 chars.
func lastLines(s string, n int) []string {
	lines := strings.Split(s, "\n")
	// Filter non-empty.
	var nonEmpty []string
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if trimmed != "" {
			if len(trimmed) > 70 {
				trimmed = trimmed[:67] + "..."
			}
			nonEmpty = append(nonEmpty, trimmed)
		}
	}
	if len(nonEmpty) > n {
		nonEmpty = nonEmpty[len(nonEmpty)-n:]
	}
	return nonEmpty
}

func truncateTopic(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
